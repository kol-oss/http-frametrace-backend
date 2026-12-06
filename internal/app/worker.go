package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/kol-oss/http-frametrace-backend/internal/adapters/postgres"
	"github.com/kol-oss/http-frametrace-backend/internal/adapters/redisstore"
	"github.com/kol-oss/http-frametrace-backend/internal/domain"
	"github.com/kol-oss/http-frametrace-backend/internal/ports"
)

type Worker struct {
	DB                *postgres.Store
	Redis             *redisstore.Store
	Runner            ports.DockerRunner
	Normalizer        ports.CaptureNormalizer
	Log               *slog.Logger
	MaxConcurrentRuns int
	PollInterval      time.Duration
	RunHardTimeout    time.Duration
	ResultTTL         time.Duration
}

func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.PollInterval)
	defer ticker.Stop()
	w.reconcileStartup(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.tick(ctx)
		}
	}
}

func (w *Worker) reconcileStartup(ctx context.Context) {
	runs, err := w.DB.ListNonTerminal(ctx)
	if err != nil {
		w.Log.Error("reconcile list failed", "error", err)
		return
	}
	for _, r := range runs {
		switch r.Status {
		case domain.RunQueued:

			// re-enqueue if missing; best effort
			_ = w.Redis.Enqueue(ctx, r.RunID, r.CreatedAt)
		case domain.RunRunning, domain.RunProcessing:

			// Orphaned after restart: mark failed and cleanup.
			_ = w.Runner.CleanupRun(ctx, r.RunID)
			now := time.Now().UTC()
			_, err := w.DB.UpdateRunStatus(ctx, r.RunID, r.Status, domain.RunFailed, ports.RunStatusPatch{EndedAt: &now, ClearQueuePos: true, Error: &domain.RunError{Code: "orphan_reconciled", Message: "Run was interrupted by backend restart"}})
			if err != nil {
				w.Log.Error("reconcile update failed", "run_id", r.RunID, "error", err)
			}
			_ = w.Redis.ClearUserActiveRun(ctx, r.OwnerUserID, r.RunID)
			w.Log.Info("run reconciled as failed", "run_id", r.RunID, "previous_status", r.Status)
		}
	}
	_ = w.DB.DeleteExpiredResults(ctx)
}

func (w *Worker) tick(ctx context.Context) {
	_ = w.DB.DeleteExpiredResults(ctx)
	running, err := w.DB.CountRunningGlobal(ctx)
	if err != nil {
		w.Log.Error("count running failed", "error", err)
		return
	}
	if running >= w.MaxConcurrentRuns {
		return
	}
	runID, ok, err := w.Redis.ClaimNext(ctx)
	if err != nil {
		w.Log.Error("queue claim failed", "error", err)
		return
	}
	if !ok {
		return
	}
	locked, err := w.Redis.AcquireRunLock(ctx, runID, w.RunHardTimeout+2*time.Minute)
	if err != nil || !locked {
		return
	}
	go func() {
		defer func() { _ = w.Redis.ReleaseRunLock(context.Background(), runID) }()
		w.executeRun(context.Background(), runID)
	}()
}

func (w *Worker) executeRun(ctx context.Context, runID string) {
	run, err := w.DB.GetRunByIDAnyOwner(ctx, runID)
	if err != nil {
		w.Log.Error("load run failed", "run_id", runID, "error", err)
		return
	}
	if run.Status != domain.RunQueued {
		return
	}
	now := time.Now().UTC()
	run, err = w.DB.UpdateRunStatus(ctx, runID, domain.RunQueued, domain.RunRunning, ports.RunStatusPatch{StartedAt: &now, ClearQueuePos: true})
	if err != nil {
		w.Log.Info("run claim skipped", "run_id", runID, "error", err)
		return
	}
	w.Log.Info("run started", "run_id", run.RunID, "user_id", run.OwnerUserID)
	runCtx, cancel := context.WithTimeout(ctx, w.RunHardTimeout)
	defer cancel()
	artifacts, runErr := w.Runner.RunSimulation(runCtx, run)

	// Always attempt cleanup.
	_ = w.Runner.CleanupRun(ctx, run.RunID)

	if runErr != nil {
		status := domain.RunFailed
		code := "run_failed"
		msg := "Simulation failed"
		if runCtx.Err() == context.DeadlineExceeded {
			status = domain.RunTimedOut
			code = "run_timed_out"
			msg = "Simulation exceeded the hard runtime limit"
		}
		end := time.Now().UTC()
		_, _ = w.DB.UpdateRunStatus(ctx, run.RunID, domain.RunRunning, status, ports.RunStatusPatch{EndedAt: &end, Error: &domain.RunError{Code: code, Message: msg}})
		_ = w.Redis.ClearUserActiveRun(ctx, run.OwnerUserID, run.RunID)
		w.Log.Error("run finished with error", "run_id", run.RunID, "status", status, "error", runErr)
		return
	}

	// processing
	_, err = w.DB.UpdateRunStatus(ctx, run.RunID, domain.RunRunning, domain.RunProcessing, ports.RunStatusPatch{})
	if err != nil {
		w.Log.Error("mark processing failed", "run_id", run.RunID, "error", err)
		return
	}
	w.Log.Info("run processing", "run_id", run.RunID)
	result, err := w.Normalizer.Normalize(ctx, run, artifacts)
	if err != nil {
		end := time.Now().UTC()
		_, _ = w.DB.UpdateRunStatus(ctx, run.RunID, domain.RunProcessing, domain.RunFailed, ports.RunStatusPatch{EndedAt: &end, Error: &domain.RunError{Code: "normalization_failed", Message: "Failed to process simulation result"}})
		_ = w.Redis.ClearUserActiveRun(ctx, run.OwnerUserID, run.RunID)
		w.Log.Error("normalization failed", "run_id", run.RunID, "error", err)
		return
	}
	end := time.Now().UTC()
	run.Status = domain.RunCompleted
	run.EndedAt = &end
	run.QueuePosition = nil
	result.Run = run
	if err := w.DB.SaveRunResult(ctx, run.RunID, result, end.Add(w.ResultTTL)); err != nil {
		_, _ = w.DB.UpdateRunStatus(ctx, run.RunID, domain.RunProcessing, domain.RunFailed, ports.RunStatusPatch{EndedAt: &end, Error: &domain.RunError{Code: "result_store_failed", Message: "Failed to store simulation result"}})
		_ = w.Redis.ClearUserActiveRun(ctx, run.OwnerUserID, run.RunID)
		w.Log.Error("save result failed", "run_id", run.RunID, "error", err)
		return
	}
	_, err = w.DB.UpdateRunStatus(ctx, run.RunID, domain.RunProcessing, domain.RunCompleted, ports.RunStatusPatch{EndedAt: &end, ClearQueuePos: true})
	if err != nil {
		w.Log.Error("mark completed failed", "run_id", run.RunID, "error", err)
		return
	}
	_ = w.Redis.ClearUserActiveRun(ctx, run.OwnerUserID, run.RunID)
	w.Log.Info("run completed", "run_id", run.RunID)
}
