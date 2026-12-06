-- +goose Up
CREATE TABLE IF NOT EXISTS users (
    id TEXT PRIMARY KEY,
    provider TEXT NOT NULL,
    provider_subject TEXT NOT NULL,
    email TEXT NOT NULL,
    name TEXT NOT NULL,
    avatar_url TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(provider, provider_subject)
);

CREATE TABLE IF NOT EXISTS sessions (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ NULL
);
CREATE INDEX IF NOT EXISTS sessions_user_id_idx ON sessions(user_id);
CREATE INDEX IF NOT EXISTS sessions_expires_at_idx ON sessions(expires_at);

CREATE TABLE IF NOT EXISTS scenarios (
    id TEXT PRIMARY KEY,
    owner_user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    config_json JSONB NOT NULL,
    schema_version TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS scenarios_owner_idx ON scenarios(owner_user_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS runs (
    run_id TEXT PRIMARY KEY,
    owner_user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status TEXT NOT NULL CHECK (status IN ('queued','running','processing','completed','failed','cancelled','timed_out')),
    protocol TEXT NOT NULL CHECK (protocol IN ('http2','http3')),
    config_json JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    started_at TIMESTAMPTZ NULL,
    ended_at TIMESTAMPTZ NULL,
    queue_position INT NULL,
    error_code TEXT NULL,
    error_message TEXT NULL,
    idempotency_key TEXT NULL,
    result_available BOOLEAN NOT NULL DEFAULT FALSE,
    result_expires_at TIMESTAMPTZ NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS runs_owner_created_idx ON runs(owner_user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS runs_status_created_idx ON runs(status, created_at ASC);
CREATE UNIQUE INDEX IF NOT EXISTS runs_owner_idempotency_idx ON runs(owner_user_id, idempotency_key) WHERE idempotency_key IS NOT NULL;
-- Enforce one active run per user (queued/running/processing) at DB level.
CREATE UNIQUE INDEX IF NOT EXISTS runs_one_active_per_user_idx ON runs(owner_user_id)
WHERE status IN ('queued','running','processing');

CREATE TABLE IF NOT EXISTS run_results (
    run_id TEXT PRIMARY KEY REFERENCES runs(run_id) ON DELETE CASCADE,
    timeline_json JSONB NOT NULL,
    metrics_json JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS run_results_expires_at_idx ON run_results(expires_at);

-- +goose Down
DROP TABLE IF EXISTS run_results;
DROP TABLE IF EXISTS runs;
DROP TABLE IF EXISTS scenarios;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS users;
