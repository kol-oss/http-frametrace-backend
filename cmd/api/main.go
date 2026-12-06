package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kol-oss/http-frametrace-backend/internal/adapters/capture"
	"github.com/kol-oss/http-frametrace-backend/internal/adapters/dockerunner"
	"github.com/kol-oss/http-frametrace-backend/internal/adapters/httpapi"
	"github.com/kol-oss/http-frametrace-backend/internal/adapters/oidc"
	"github.com/kol-oss/http-frametrace-backend/internal/adapters/postgres"
	"github.com/kol-oss/http-frametrace-backend/internal/adapters/redisstore"
	"github.com/kol-oss/http-frametrace-backend/internal/app"
	"github.com/kol-oss/http-frametrace-backend/internal/platform/config"
	"github.com/kol-oss/http-frametrace-backend/internal/platform/logging"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.New(slog.NewJSONHandler(os.Stdout, nil)).Error("config error", "error", err)
		os.Exit(1)
	}
	log := logging.New(getenv("LOG_LEVEL", "info"))
	log.Info("starting http-frametrace-backend", "env", cfg.Env, "addr", cfg.HTTPAddr)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := postgres.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("db connect failed", "error", err)
		os.Exit(1)
	}
	defer db.Close()
	if err := runMigrations(ctx, db); err != nil {
		log.Error("migrations failed", "error", err)
		os.Exit(1)
	}

	rdb, err := redisstore.New(cfg.RedisURL)
	if err != nil {
		log.Error("redis connect failed", "error", err)
		os.Exit(1)
	}
	defer rdb.Close()

	oidcSvc, err := oidc.New(cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.GoogleRedirectURL, cfg.GitHubClientID, cfg.GitHubClientSecret, cfg.GitHubRedirectURL)
	if err != nil {
		log.Error("oidc init failed", "error", err)
		os.Exit(1)
	}

	svc := &app.Service{DB: db, Redis: rdb, Log: log, MaxQueueLength: cfg.MaxQueueLength, MaxConcurrentRuns: cfg.MaxConcurrentRuns, ResultTTL: cfg.ResultTTL}
	worker := &app.Worker{DB: db, Redis: rdb, Runner: &dockerunner.Runner{NetworkPrefix: cfg.DockerNetworkPrefix, ServerImage: cfg.SimServerImage, ClientImage: cfg.SimClientImage}, Normalizer: &capture.Normalizer{}, Log: log, MaxConcurrentRuns: cfg.MaxConcurrentRuns, PollInterval: cfg.WorkerPollInterval, RunHardTimeout: cfg.RunHardTimeout, ResultTTL: cfg.ResultTTL}
	go worker.Run(ctx)

	api := httpapi.New(&httpapi.Handler{Cfg: httpapi.Config{SessionCookieName: cfg.SessionCookieName, SessionSecret: cfg.SessionSecret, SessionTTL: cfg.SessionTTL, SessionSecure: cfg.SessionSecure, SessionSameSite: cfg.SessionSameSite, FrontendURL: cfg.FrontendURL}, Log: log, Svc: svc, DB: db, Auth: oidcSvc})

	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: api, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Info("http server listening", "addr", cfg.HTTPAddr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Error("http server failed", "error", err)
		os.Exit(1)
	}
	log.Info("shutdown complete")
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
