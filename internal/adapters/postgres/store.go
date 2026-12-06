package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kol-oss/http-frametrace-backend/internal/domain"
	"github.com/kol-oss/http-frametrace-backend/internal/ports"
)

type Store struct{ Pool *pgxpool.Pool }

func New(ctx context.Context, databaseURL string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse db config: %w", err)
	}
	cfg.MaxConns = 10
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect db: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping db: %w", err)
	}
	return &Store{Pool: pool}, nil
}
func (s *Store) Close() {
	if s.Pool != nil {
		s.Pool.Close()
	}
}

func (s *Store) UpsertOIDCUser(ctx context.Context, provider, subject, email, name string, avatarURL *string) (domain.User, error) {
	id := "usr_" + provider + "_" + subject
	if len(id) > 128 {
		id = id[:128]
	}
	var u domain.User
	err := s.Pool.QueryRow(ctx, `
INSERT INTO users (id, provider, provider_subject, email, name, avatar_url)
VALUES ($1,$2,$3,$4,$5,$6)
ON CONFLICT (provider, provider_subject) DO UPDATE SET
  email=EXCLUDED.email, name=EXCLUDED.name, avatar_url=EXCLUDED.avatar_url, updated_at=NOW()
RETURNING id, provider, email, name, avatar_url`, id, provider, subject, email, name, avatarURL).Scan(&u.ID, &u.Provider, &u.Email, &u.Name, &u.AvatarURL)
	if err != nil {
		return domain.User{}, fmt.Errorf("upsert user: %w", err)
	}
	return u, nil
}
func (s *Store) GetByID(ctx context.Context, id string) (domain.User, error) {
	var u domain.User
	err := s.Pool.QueryRow(ctx, `SELECT id, provider, email, name, avatar_url FROM users WHERE id=$1`, id).Scan(&u.ID, &u.Provider, &u.Email, &u.Name, &u.AvatarURL)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.User{}, fmt.Errorf("get user: %w", err)
	}
	return u, nil
}

func (s *Store) CreateSession(ctx context.Context, sessionID, userID string, expiresAt time.Time) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO sessions (id, user_id, expires_at) VALUES ($1,$2,$3)`, sessionID, userID, expiresAt)
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}
func (s *Store) GetSession(ctx context.Context, sessionID string) (string, time.Time, bool, error) {
	var userID string
	var expiresAt time.Time
	var revokedAt *time.Time
	err := s.Pool.QueryRow(ctx, `SELECT user_id, expires_at, revoked_at FROM sessions WHERE id=$1`, sessionID).Scan(&userID, &expiresAt, &revokedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", time.Time{}, false, domain.ErrNotFound
	}
	if err != nil {
		return "", time.Time{}, false, fmt.Errorf("get session: %w", err)
	}
	return userID, expiresAt, revokedAt != nil, nil
}
func (s *Store) RevokeSession(ctx context.Context, sessionID string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE sessions SET revoked_at=NOW() WHERE id=$1 AND revoked_at IS NULL`, sessionID)
	if err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	return nil
}
func (s *Store) DeleteExpiredSessions(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at < NOW() OR revoked_at IS NOT NULL`)
	return err
}

// ScenarioRepository
func (s *Store) CreateScenario(ctx context.Context, sc domain.SavedScenario) (domain.SavedScenario, error) {
	cfg, err := json.Marshal(sc.Config)
	if err != nil {
		return domain.SavedScenario{}, fmt.Errorf("marshal config: %w", err)
	}
	err = s.Pool.QueryRow(ctx, `INSERT INTO scenarios (id, owner_user_id, name, config_json, schema_version) VALUES ($1,$2,$3,$4,$5) RETURNING created_at, updated_at`, sc.ID, sc.OwnerUserID, sc.Name, cfg, sc.Config.SchemaVersion).Scan(&sc.CreatedAt, &sc.UpdatedAt)
	if err != nil {
		return domain.SavedScenario{}, fmt.Errorf("create scenario: %w", err)
	}
	return sc, nil
}
func (s *Store) ListByOwner(ctx context.Context, ownerUserID string) ([]domain.SavedScenario, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id, owner_user_id, name, config_json, created_at, updated_at FROM scenarios WHERE owner_user_id=$1 ORDER BY updated_at DESC`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list scenarios: %w", err)
	}
	defer rows.Close()
	var out []domain.SavedScenario
	for rows.Next() {
		var sc domain.SavedScenario
		var cfg []byte
		if err := rows.Scan(&sc.ID, &sc.OwnerUserID, &sc.Name, &cfg, &sc.CreatedAt, &sc.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan scenario: %w", err)
		}
		if err := json.Unmarshal(cfg, &sc.Config); err != nil {
			return nil, fmt.Errorf("unmarshal scenario config: %w", err)
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}
func (s *Store) GetScenarioByID(ctx context.Context, ownerUserID, scenarioID string) (domain.SavedScenario, error) {
	var sc domain.SavedScenario
	var cfg []byte
	err := s.Pool.QueryRow(ctx, `SELECT id, owner_user_id, name, config_json, created_at, updated_at FROM scenarios WHERE owner_user_id=$1 AND id=$2`, ownerUserID, scenarioID).Scan(&sc.ID, &sc.OwnerUserID, &sc.Name, &cfg, &sc.CreatedAt, &sc.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.SavedScenario{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.SavedScenario{}, fmt.Errorf("get scenario: %w", err)
	}
	if err := json.Unmarshal(cfg, &sc.Config); err != nil {
		return domain.SavedScenario{}, fmt.Errorf("unmarshal scenario config: %w", err)
	}
	return sc, nil
}
func (s *Store) UpdateScenario(ctx context.Context, sc domain.SavedScenario) (domain.SavedScenario, error) {
	cfg, err := json.Marshal(sc.Config)
	if err != nil {
		return domain.SavedScenario{}, fmt.Errorf("marshal config: %w", err)
	}
	err = s.Pool.QueryRow(ctx, `UPDATE scenarios SET name=$3, config_json=$4, schema_version=$5, updated_at=NOW() WHERE owner_user_id=$1 AND id=$2 RETURNING created_at, updated_at`, sc.OwnerUserID, sc.ID, sc.Name, cfg, sc.Config.SchemaVersion).Scan(&sc.CreatedAt, &sc.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.SavedScenario{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.SavedScenario{}, fmt.Errorf("update scenario: %w", err)
	}
	return sc, nil
}
func (s *Store) DeleteScenario(ctx context.Context, ownerUserID, scenarioID string) error {
	ct, err := s.Pool.Exec(ctx, `DELETE FROM scenarios WHERE owner_user_id=$1 AND id=$2`, ownerUserID, scenarioID)
	if err != nil {
		return fmt.Errorf("delete scenario: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func scanRun(row pgx.Row) (domain.Run, error) {
	var r domain.Run
	var cfg []byte
	var errCode, errMsg *string
	var qpos *int
	err := row.Scan(&r.RunID, &r.OwnerUserID, &r.Status, &r.Protocol, &cfg, &r.CreatedAt, &r.StartedAt, &r.EndedAt, &qpos, &errCode, &errMsg)
	if err != nil {
		return domain.Run{}, err
	}
	r.QueuePosition = qpos
	if errCode != nil || errMsg != nil {
		r.Error = &domain.RunError{}
		if errCode != nil {
			r.Error.Code = *errCode
		}
		if errMsg != nil {
			r.Error.Message = *errMsg
		}
	}
	if err := json.Unmarshal(cfg, &r.Config); err != nil {
		return domain.Run{}, fmt.Errorf("unmarshal run config: %w", err)
	}
	return r, nil
}

const runSelect = `SELECT run_id, owner_user_id, status, protocol, config_json, created_at, started_at, ended_at, queue_position, error_code, error_message FROM runs`

func (s *Store) CreateRun(ctx context.Context, run domain.Run, idempotencyKey string) (domain.Run, error) {
	cfg, err := json.Marshal(run.Config)
	if err != nil {
		return domain.Run{}, fmt.Errorf("marshal config: %w", err)
	}
	var errCode, errMsg *string
	if run.Error != nil {
		errCode = &run.Error.Code
		errMsg = &run.Error.Message
	}
	var idem any
	if strings.TrimSpace(idempotencyKey) != "" {
		idem = idempotencyKey
	}
	_, err = s.Pool.Exec(ctx, `INSERT INTO runs (run_id, owner_user_id, status, protocol, config_json, created_at, queue_position, error_code, error_message, idempotency_key) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		run.RunID, run.OwnerUserID, string(run.Status), string(run.Protocol), cfg, run.CreatedAt, run.QueuePosition, errCode, errMsg, idem)
	if err != nil {
		return domain.Run{}, err
	}
	return run, nil
}
func (s *Store) GetRunByID(ctx context.Context, ownerUserID, runID string) (domain.Run, error) {
	r, err := scanRun(s.Pool.QueryRow(ctx, runSelect+` WHERE owner_user_id=$1 AND run_id=$2`, ownerUserID, runID))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Run{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Run{}, fmt.Errorf("get run: %w", err)
	}
	return r, nil
}
func (s *Store) GetRunByIDAnyOwner(ctx context.Context, runID string) (domain.Run, error) {
	r, err := scanRun(s.Pool.QueryRow(ctx, runSelect+` WHERE run_id=$1`, runID))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Run{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Run{}, fmt.Errorf("get run: %w", err)
	}
	return r, nil
}
func (s *Store) GetCurrentRunForUser(ctx context.Context, ownerUserID string) (*domain.Run, error) {
	r, err := scanRun(s.Pool.QueryRow(ctx, runSelect+` WHERE owner_user_id=$1 AND status IN ('queued','running','processing') ORDER BY created_at DESC LIMIT 1`, ownerUserID))
	if err == nil {
		return &r, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("get current active run: %w", err)
	}
	r2, err2 := scanRun(s.Pool.QueryRow(ctx, runSelect+` WHERE owner_user_id=$1 AND status IN ('completed','failed','cancelled','timed_out') AND (result_available = TRUE OR ended_at > NOW() - INTERVAL '30 minutes') ORDER BY created_at DESC LIMIT 1`, ownerUserID))
	if errors.Is(err2, pgx.ErrNoRows) {
		return nil, nil
	}
	if err2 != nil {
		return nil, fmt.Errorf("get current terminal run: %w", err2)
	}
	return &r2, nil
}
func (s *Store) GetRunByIdempotencyKey(ctx context.Context, ownerUserID, key string) (*domain.Run, error) {
	r, err := scanRun(s.Pool.QueryRow(ctx, runSelect+` WHERE owner_user_id=$1 AND idempotency_key=$2`, ownerUserID, key))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get run by idempotency: %w", err)
	}
	return &r, nil
}
func (s *Store) CountRunningGlobal(ctx context.Context) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM runs WHERE status IN ('running','processing')`).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count running global: %w", err)
	}
	return n, nil
}
func (s *Store) CountQueued(ctx context.Context) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM runs WHERE status='queued'`).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count queued: %w", err)
	}
	return n, nil
}
func (s *Store) ListQueuedFIFO(ctx context.Context, limit int) ([]domain.Run, error) {
	rows, err := s.Pool.Query(ctx, runSelect+` WHERE status='queued' ORDER BY created_at ASC LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("list queued: %w", err)
	}
	defer rows.Close()
	var out []domain.Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, fmt.Errorf("scan queued run: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
func (s *Store) ListNonTerminal(ctx context.Context) ([]domain.Run, error) {
	rows, err := s.Pool.Query(ctx, runSelect+` WHERE status IN ('queued','running','processing') ORDER BY created_at ASC`)
	if err != nil {
		return nil, fmt.Errorf("list nonterminal: %w", err)
	}
	defer rows.Close()
	var out []domain.Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
func (s *Store) UpdateRunStatus(ctx context.Context, runID string, from, to domain.RunStatus, patch ports.RunStatusPatch) (domain.Run, error) {
	var errCode, errMsg *string
	if patch.Error != nil {
		errCode = &patch.Error.Code
		errMsg = &patch.Error.Message
	}
	r, err := scanRun(s.Pool.QueryRow(ctx, `
UPDATE runs SET status=$3,
  started_at = COALESCE($4, started_at),
  ended_at = COALESCE($5, ended_at),
  queue_position = CASE WHEN $6 THEN NULL ELSE COALESCE($7, queue_position) END,
  error_code = COALESCE($8, error_code),
  error_message = COALESCE($9, error_message),
  updated_at = NOW()
WHERE run_id=$1 AND status=$2
RETURNING run_id, owner_user_id, status, protocol, config_json, created_at, started_at, ended_at, queue_position, error_code, error_message
`, runID, string(from), string(to), patch.StartedAt, patch.EndedAt, patch.ClearQueuePos, patch.QueuePosition, errCode, errMsg))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Run{}, domain.ErrConflict
	}
	if err != nil {
		return domain.Run{}, fmt.Errorf("update run status: %w", err)
	}
	return r, nil
}
func (s *Store) SaveRunResult(ctx context.Context, runID string, result domain.SimulationResult, expiresAt time.Time) error {
	timeline, err := json.Marshal(result.Timeline)
	if err != nil {
		return fmt.Errorf("marshal timeline: %w", err)
	}
	metrics, err := json.Marshal(result.Metrics)
	if err != nil {
		return fmt.Errorf("marshal metrics: %w", err)
	}
	_, err = s.Pool.Exec(ctx, `INSERT INTO run_results (run_id, timeline_json, metrics_json, expires_at) VALUES ($1,$2,$3,$4)
ON CONFLICT (run_id) DO UPDATE SET timeline_json=EXCLUDED.timeline_json, metrics_json=EXCLUDED.metrics_json, expires_at=EXCLUDED.expires_at`, runID, timeline, metrics, expiresAt)
	if err != nil {
		return fmt.Errorf("save run result: %w", err)
	}
	_, err = s.Pool.Exec(ctx, `UPDATE runs SET result_available=TRUE, result_expires_at=$2, updated_at=NOW() WHERE run_id=$1`, runID, expiresAt)
	return err
}
func (s *Store) GetRunResult(ctx context.Context, ownerUserID, runID string) (*domain.SimulationResult, error) {
	var timelineJSON, metricsJSON, cfgJSON []byte
	var run domain.Run
	var errCode, errMsg *string
	var qpos *int
	err := s.Pool.QueryRow(ctx, `
SELECT r.run_id, r.owner_user_id, r.status, r.protocol, r.config_json, r.created_at, r.started_at, r.ended_at, r.queue_position, r.error_code, r.error_message,
       rr.timeline_json, rr.metrics_json
FROM runs r JOIN run_results rr ON rr.run_id = r.run_id
WHERE r.run_id=$1 AND r.owner_user_id=$2 AND rr.expires_at > NOW()`, runID, ownerUserID).Scan(&run.RunID, &run.OwnerUserID, &run.Status, &run.Protocol, &cfgJSON, &run.CreatedAt, &run.StartedAt, &run.EndedAt, &qpos, &errCode, &errMsg, &timelineJSON, &metricsJSON)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get run result: %w", err)
	}
	run.QueuePosition = qpos
	if errCode != nil || errMsg != nil {
		run.Error = &domain.RunError{}
		if errCode != nil {
			run.Error.Code = *errCode
		}
		if errMsg != nil {
			run.Error.Message = *errMsg
		}
	}
	if err := json.Unmarshal(cfgJSON, &run.Config); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}
	var timeline []domain.TimelineEvent
	if err := json.Unmarshal(timelineJSON, &timeline); err != nil {
		return nil, fmt.Errorf("unmarshal timeline: %w", err)
	}
	var metrics domain.MetricSummary
	if err := json.Unmarshal(metricsJSON, &metrics); err != nil {
		return nil, fmt.Errorf("unmarshal metrics: %w", err)
	}
	return &domain.SimulationResult{Run: run, Timeline: timeline, Metrics: metrics}, nil
}
func (s *Store) DeleteExpiredResults(ctx context.Context) error {
	if _, err := s.Pool.Exec(ctx, `DELETE FROM run_results WHERE expires_at <= NOW()`); err != nil {
		return err
	}
	_, err := s.Pool.Exec(ctx, `UPDATE runs SET result_available=FALSE WHERE result_expires_at IS NOT NULL AND result_expires_at <= NOW()`)
	return err
}

// Ensure interface satisfaction for scenario repo methods with expected names.
func (s *Store) CreateSc(ctx context.Context, sc domain.SavedScenario) (domain.SavedScenario, error) {
	return s.CreateScenario(ctx, sc)
}
func (s *Store) ListByOwnerSc(ctx context.Context, ownerUserID string) ([]domain.SavedScenario, error) {
	return s.ListByOwner(ctx, ownerUserID)
}
func (s *Store) GetByIDSc(ctx context.Context, ownerUserID, scenarioID string) (domain.SavedScenario, error) {
	return s.GetScenarioByID(ctx, ownerUserID, scenarioID)
}
func (s *Store) UpdateSc(ctx context.Context, sc domain.SavedScenario) (domain.SavedScenario, error) {
	return s.UpdateScenario(ctx, sc)
}
func (s *Store) DeleteSc(ctx context.Context, ownerUserID, scenarioID string) error {
	return s.DeleteScenario(ctx, ownerUserID, scenarioID)
}
