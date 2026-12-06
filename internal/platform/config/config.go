package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Env                 string
	HTTPAddr            string
	PublicBaseURL       string
	FrontendURL         string
	DatabaseURL         string
	RedisURL            string
	SessionCookieName   string
	SessionSecret       string
	SessionTTL          time.Duration
	SessionSecure       bool
	SessionSameSite     string
	GoogleClientID      string
	GoogleClientSecret  string
	GoogleRedirectURL   string
	GitHubClientID      string
	GitHubClientSecret  string
	GitHubRedirectURL   string
	MaxConcurrentRuns   int
	MaxQueueLength      int
	RunHardTimeout      time.Duration
	ResultTTL           time.Duration
	WorkerPollInterval  time.Duration
	SimClientImage      string
	SimServerImage      string
	DockerNetworkPrefix string
}

func Load() (Config, error) {
	cfg := Config{
		Env:                 getenv("APP_ENV", "development"),
		HTTPAddr:            getenv("HTTP_ADDR", ":8080"),
		PublicBaseURL:       getenv("PUBLIC_BASE_URL", "http://localhost:8080"),
		FrontendURL:         getenv("FRONTEND_URL", "http://localhost:5173"),
		DatabaseURL:         getenv("DATABASE_URL", "postgres://httpframetrace:httpframetrace@localhost:5432/httpframetrace?sslmode=disable"),
		RedisURL:            getenv("REDIS_URL", "redis://localhost:6379/0"),
		SessionCookieName:   getenv("SESSION_COOKIE_NAME", "httpframetrace_session"),
		SessionSecret:       getenv("SESSION_SECRET", "dev-insecure-session-secret-change-me"),
		SessionTTL:          getduration("SESSION_TTL", 24*time.Hour),
		SessionSecure:       getbool("SESSION_COOKIE_SECURE", false),
		SessionSameSite:     getenv("SESSION_COOKIE_SAMESITE", "Lax"),
		GoogleClientID:      os.Getenv("OIDC_GOOGLE_CLIENT_ID"),
		GoogleClientSecret:  os.Getenv("OIDC_GOOGLE_CLIENT_SECRET"),
		GoogleRedirectURL:   getenv("OIDC_GOOGLE_REDIRECT_URL", "http://localhost:8080/api/v1/auth/callback/google"),
		GitHubClientID:      os.Getenv("OIDC_GITHUB_CLIENT_ID"),
		GitHubClientSecret:  os.Getenv("OIDC_GITHUB_CLIENT_SECRET"),
		GitHubRedirectURL:   getenv("OIDC_GITHUB_REDIRECT_URL", "http://localhost:8080/api/v1/auth/callback/github"),
		MaxConcurrentRuns:   getint("MAX_CONCURRENT_RUNS", 2),
		MaxQueueLength:      getint("MAX_QUEUE_LENGTH", 20),
		RunHardTimeout:      getduration("RUN_HARD_TIMEOUT", 90*time.Second),
		ResultTTL:           getduration("RESULT_TTL", 30*time.Minute),
		WorkerPollInterval:  getduration("WORKER_POLL_INTERVAL", 1*time.Second),
		SimClientImage:      getenv("SIM_CLIENT_IMAGE", "httpframetrace-sim-client:dev"),
		SimServerImage:      getenv("SIM_SERVER_IMAGE", "httpframetrace-sim-server:dev"),
		DockerNetworkPrefix: getenv("DOCKER_NETWORK_PREFIX", "hft"),
	}
	if cfg.MaxConcurrentRuns < 1 || cfg.MaxConcurrentRuns > 10 {
		return Config{}, fmt.Errorf("MAX_CONCURRENT_RUNS must be between 1 and 10")
	}
	if cfg.MaxQueueLength < 1 {
		return Config{}, fmt.Errorf("MAX_QUEUE_LENGTH must be >= 1")
	}
	if cfg.SessionSecret == "" || len(cfg.SessionSecret) < 16 {
		return Config{}, fmt.Errorf("SESSION_SECRET must be set and at least 16 chars")
	}
	if cfg.SessionSameSite != "Lax" && cfg.SessionSameSite != "Strict" {
		return Config{}, fmt.Errorf("SESSION_COOKIE_SAMESITE must be Lax or Strict")
	}
	if cfg.Env != "development" && !cfg.SessionSecure {
		// allow explicit override but warn by requiring explicitness in docs; keep strict default in non-dev
	}
	_ = strings.TrimSpace
	return cfg, nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
func getint(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}
func getbool(key string, def bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}
func getduration(key string, def time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}
