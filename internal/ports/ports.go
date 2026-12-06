package ports

import (
	"context"
	"time"

	"github.com/kol-oss/http-frametrace-backend/internal/domain"
)

type Clock interface{ Now() time.Time }

type IDGenerator interface{ New(prefix string) string }

type UserRepository interface {
	UpsertOIDCUser(ctx context.Context, provider, subject, email, name string, avatarURL *string) (domain.User, error)
	GetByID(ctx context.Context, id string) (domain.User, error)
}

type SessionRepository interface {
	Create(ctx context.Context, sessionID, userID string, expiresAt time.Time) error
	Get(ctx context.Context, sessionID string) (userID string, expiresAt time.Time, revoked bool, err error)
	Revoke(ctx context.Context, sessionID string) error
	DeleteExpired(ctx context.Context) error
}

type ScenarioRepository interface {
	Create(ctx context.Context, s domain.SavedScenario) (domain.SavedScenario, error)
	ListByOwner(ctx context.Context, ownerUserID string) ([]domain.SavedScenario, error)
	GetByID(ctx context.Context, ownerUserID, scenarioID string) (domain.SavedScenario, error)
	Update(ctx context.Context, s domain.SavedScenario) (domain.SavedScenario, error)
	Delete(ctx context.Context, ownerUserID, scenarioID string) error
}

type RunRepository interface {
	Create(ctx context.Context, run domain.Run) (domain.Run, error)
	GetByID(ctx context.Context, ownerUserID, runID string) (domain.Run, error)
	GetByIDAnyOwner(ctx context.Context, runID string) (domain.Run, error)
	GetCurrentForUser(ctx context.Context, ownerUserID string) (*domain.Run, error)
	GetByIdempotencyKey(ctx context.Context, ownerUserID, key string) (*domain.Run, error)
	CountActiveGlobal(ctx context.Context) (int, error)
	CountQueued(ctx context.Context) (int, error)
	ListQueuedFIFO(ctx context.Context, limit int) ([]domain.Run, error)
	ListNonTerminal(ctx context.Context) ([]domain.Run, error)
	UpdateStatus(ctx context.Context, runID string, from, to domain.RunStatus, patch RunStatusPatch) (domain.Run, error)
	MarkResultAvailable(ctx context.Context, runID string, expiresAt time.Time) error
	SaveResult(ctx context.Context, runID string, result domain.SimulationResult, expiresAt time.Time) error
	GetResult(ctx context.Context, ownerUserID, runID string) (*domain.SimulationResult, error)
	DeleteExpiredResults(ctx context.Context) error
}

type RunStatusPatch struct {
	StartedAt     *time.Time
	EndedAt       *time.Time
	QueuePosition *int
	ClearQueuePos bool
	Error         *domain.RunError
}

type Queue interface {
	Enqueue(ctx context.Context, runID string, createdAt time.Time) error
	Remove(ctx context.Context, runID string) error
	ClaimNext(ctx context.Context) (runID string, ok bool, err error)
	QueueLength(ctx context.Context) (int64, error)
	SetUserActiveRun(ctx context.Context, userID, runID string, ttl time.Duration) (bool, error)
	ClearUserActiveRun(ctx context.Context, userID, runID string) error
	GetUserActiveRun(ctx context.Context, userID string) (string, error)
	SetIdempotency(ctx context.Context, userID, key, runID string, ttl time.Duration) error
	GetIdempotency(ctx context.Context, userID, key string) (string, bool, error)
	AcquireRunLock(ctx context.Context, runID string, ttl time.Duration) (bool, error)
	ReleaseRunLock(ctx context.Context, runID string) error
}

type DockerRunner interface {
	RunSimulation(ctx context.Context, run domain.Run) (CaptureArtifacts, error)
	CleanupRun(ctx context.Context, runID string) error
	ReconcileOrphans(ctx context.Context, knownActiveRunIDs []string) error
}

type CaptureArtifacts struct {
	RunID     string
	Protocol  domain.Protocol
	EventsRaw []byte // sanitized/structured JSONL from runner; may be empty in fallback
	StartedAt time.Time
	EndedAt   time.Time

	// Optional counters from runner
	TotalRequests     int
	CompletedRequests int
	FailedRequests    int
	TotalBytes        int64
}

type CaptureNormalizer interface {
	Normalize(ctx context.Context, run domain.Run, artifacts CaptureArtifacts) (domain.SimulationResult, error)
}

type OIDCProvider interface {
	AuthURL(provider, state, nonce string) (string, error)
	Exchange(ctx context.Context, provider, code string) (OIDCIdentity, error)
}

type OIDCIdentity struct {
	Provider  string
	Subject   string
	Email     string
	Name      string
	AvatarURL *string
}
