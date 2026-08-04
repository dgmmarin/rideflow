-- Idempotency key storage for auth service (US-005).
CREATE TABLE IF NOT EXISTS idempotency_records (
    key        TEXT        PRIMARY KEY,
    payload    JSONB       NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_idempotency_expires ON idempotency_records (expires_at);
