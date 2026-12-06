package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/kol-oss/http-frametrace-backend/internal/adapters/postgres"
	"github.com/kol-oss/http-frametrace-backend/internal/adapters/redisstore"
	"github.com/kol-oss/http-frametrace-backend/internal/domain"
	"github.com/kol-oss/http-frametrace-backend/internal/platform/clock"
	"github.com/kol-oss/http-frametrace-backend/internal/platform/id"
	"github.com/kol-oss/http-frametrace-backend/internal/ports"
)

type Service struct {
	DB                *postgres.Store
	Redis             *redisstore.Store
	Clock             clock.Real
	IDs               id.Random
	Log               *slog.Logger
	MaxQueueLength    int
	MaxConcurrentRuns int
	ResultTTL         time.Duration
}

func (s *Service) now() time.Time { return s.Clock.Now().UTC() }

func (s *Service) CreateScenario(ctx context.Context, ownerUserID string, in domain.SavedScenarioInput) (domain.SavedScenario, error) {
	in.Config.Name = strings.TrimSpace(in.Config.Name)
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		in.Name = in.Config.Name
	}
	in.Config.Name = in.Name

	if errs := in.Config.Validate(); len(errs) > 0 {
		return domain.SavedScenario{}, errs
	}

	sc := domain.SavedScenario{
		ID:          s.IDs.New("scn"),
		OwnerUserID: ownerUserID,
		Name:        in.Name,
		Config:      in.Config,
	}

	return s.DB.CreateScenario(ctx, sc)
}

func (s *Service) ListScenarios(ctx context.Context, ownerUserID string) ([]domain.SavedScenario, error) {
	return s.DB.ListByOwner(ctx, ownerUserID)
}

func (s *Service) GetScenario(ctx context.Context, ownerUserID, scenarioID string) (domain.SavedScenario, error) {
	return s.DB.GetScenarioByID(ctx, ownerUserID, scenarioID)
}

func (s *Service) UpdateScenario(ctx context.Context, ownerUserID, scenarioID string, in domain.SavedScenarioInput) (domain.SavedScenario, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Config.Name = strings.TrimSpace(in.Config.Name)
	if in.Name == "" {
		in.Name = in.Config.Name
	}
	in.Config.Name = in.Name

	if errs := in.Config.Validate(); len(errs) > 0 {
		return domain.SavedScenario{}, errs
	}

	existing, err := s.DB.GetScenarioByID(ctx, ownerUserID, scenarioID)
	if err != nil {
		return domain.SavedScenario{}, err
	}

	existing.Name = in.Name
	existing.Config = in.Config

	return s.DB.UpdateScenario(ctx, existing)
}

func (s *Service) DeleteScenario(ctx context.Context, ownerUserID, scenarioID string) error {
	return s.DB.DeleteScenario(ctx, ownerUserID, scenarioID)
}

func (s *Service) CreateRun(ctx context.Context, ownerUserID string, req domain.CreateRunRequest) (domain.Run, error) {
	req.Config.Name = strings.TrimSpace(req.Config.Name)
	if req.Config.Name == "" {
		req.Config.Name = "Simulation"
	}
	if errs := req.Config.Validate(); len(errs) > 0 {
		return domain.Run{}, errs
	}

	key := strings.TrimSpace(req.IdempotencyKey)
	if key != "" {
		existing, err := s.DB.GetRunByIdempotencyKey(ctx, ownerUserID, key)
		if err != nil {
			return domain.Run{}, err
		}
		if existing != nil {
			return *existing, nil
		}

		runID, ok, err := s.Redis.GetIdempotency(ctx, ownerUserID, key)
		if err == nil && ok {
			existing, err := s.DB.GetRunByID(ctx, ownerUserID, runID)
			if err == nil {
				return existing, nil
			}
		}
	}

	// Enforce one active run per user (app-level check; DB unique index is the final guard).
	cur, err := s.DB.GetCurrentRunForUser(ctx, ownerUserID)
	if err != nil {
		return domain.Run{}, err
	}
	if cur != nil && domain.IsActiveStatus(cur.Status) {
		return domain.Run{}, fmt.Errorf("%w: user already has an active run", domain.ErrConflict)
	}

	queued, err := s.DB.CountQueued(ctx)
	if err != nil {
		return domain.Run{}, err
	}
	running, err := s.DB.CountRunningGlobal(ctx)
	if err != nil {
		return domain.Run{}, err
	}
	if queued >= s.MaxQueueLength {
		return domain.Run{}, fmt.Errorf("%w: queue is full", domain.ErrQueueFull)
	}
	if running >= s.MaxConcurrentRuns && queued >= s.MaxQueueLength {
		return domain.Run{}, fmt.Errorf("%w: queue is full", domain.ErrQueueFull)
	}

	now := s.now()
	qpos := queued + 1
	run := domain.Run{
		RunID:         s.IDs.New("run"),
		OwnerUserID:   ownerUserID,
		Status:        domain.RunQueued,
		Protocol:      req.Config.Protocol,
		CreatedAt:     now,
		QueuePosition: &qpos,
		Config:        req.Config,
	}

	created, err := s.DB.CreateRun(ctx, run, key)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if strings.Contains(pgErr.ConstraintName, "idempotency") && key != "" {
				existing, e2 := s.DB.GetRunByIdempotencyKey(ctx, ownerUserID, key)
				if e2 == nil && existing != nil {
					return *existing, nil
				}
			}

			return domain.Run{}, fmt.Errorf("%w: user already has an active run", domain.ErrConflict)
		}

		return domain.Run{}, err
	}

	if key != "" {
		_ = s.Redis.SetIdempotency(ctx, ownerUserID, key, created.RunID, 24*time.Hour)
	}
	_, _ = s.Redis.SetUserActiveRun(ctx, ownerUserID, created.RunID, 2*time.Hour)

	if err := s.Redis.Enqueue(ctx, created.RunID, created.CreatedAt); err != nil {
		s.Log.Error("enqueue failed", "run_id", created.RunID, "error", err)

		_, _ = s.DB.UpdateRunStatus(ctx, created.RunID, domain.RunQueued, domain.RunFailed, structToPatch(now, &domain.RunError{
			Code:    "queue_enqueue_failed",
			Message: "Failed to enqueue run",
		}))
		_ = s.Redis.ClearUserActiveRun(ctx, ownerUserID, created.RunID)

		return domain.Run{}, fmt.Errorf("enqueue run: %w", err)
	}

	s.Log.Info("run queued", "run_id", created.RunID, "user_id", ownerUserID, "protocol", created.Protocol)

	return created, nil
}

func structToPatch(now time.Time, runErr *domain.RunError) ports.RunStatusPatch {
	return ports.RunStatusPatch{EndedAt: &now, ClearQueuePos: true, Error: runErr}
}

func (s *Service) GetRun(ctx context.Context, ownerUserID, runID string) (domain.Run, error) {
	return s.DB.GetRunByID(ctx, ownerUserID, runID)
}

func (s *Service) GetCurrentRun(ctx context.Context, ownerUserID string) (*domain.Run, error) {
	return s.DB.GetCurrentRunForUser(ctx, ownerUserID)
}

func (s *Service) GetRunResult(ctx context.Context, ownerUserID, runID string) (*domain.SimulationResult, error) {
	run, err := s.DB.GetRunByID(ctx, ownerUserID, runID)
	if err != nil {
		return nil, err
	}
	if run.Status != domain.RunCompleted {
		return nil, fmt.Errorf("%w: run is not completed", domain.ErrConflict)
	}

	return s.DB.GetRunResult(ctx, ownerUserID, runID)
}

func (s *Service) CancelRun(ctx context.Context, ownerUserID, runID string) (domain.Run, error) {
	run, err := s.DB.GetRunByID(ctx, ownerUserID, runID)
	if err != nil {
		return domain.Run{}, err
	}
	if run.Status == domain.RunCancelled {
		// Idempotent for an already cancelled queued run owned by the same user.
		return run, nil
	}
	if !domain.CanCancel(run.Status) {
		return domain.Run{}, fmt.Errorf("%w: run can be cancelled only while queued", domain.ErrConflict)
	}

	now := s.now()
	updated, err := s.DB.UpdateRunStatus(ctx, runID, domain.RunQueued, domain.RunCancelled, structToPatch2(nil, &now, true, &domain.RunError{
		Code:    "cancelled_by_user",
		Message: "Run was cancelled by user before execution started",
	}))
	if err != nil {
		return domain.Run{}, err
	}

	_ = s.Redis.Remove(ctx, runID)
	_ = s.Redis.ClearUserActiveRun(ctx, ownerUserID, runID)
	s.Log.Info("run cancelled", "run_id", runID, "user_id", ownerUserID)

	return updated, nil
}

func structToPatch2(started, ended *time.Time, clearQ bool, runErr *domain.RunError) ports.RunStatusPatch {
	return ports.RunStatusPatch{StartedAt: started, EndedAt: ended, ClearQueuePos: clearQ, Error: runErr}
}
