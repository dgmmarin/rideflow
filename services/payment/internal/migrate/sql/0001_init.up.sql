CREATE TABLE payment_methods (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL,
    token       TEXT NOT NULL,
    brand       TEXT NOT NULL,
    last4       TEXT NOT NULL,
    is_default  BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX ON payment_methods (user_id);

CREATE TABLE authorizations (
    id               TEXT PRIMARY KEY,
    trip_id          TEXT NOT NULL UNIQUE,
    rider_id         TEXT NOT NULL,
    payment_method_id TEXT NOT NULL,
    amount_minor     BIGINT NOT NULL,
    currency         TEXT NOT NULL DEFAULT 'USD',
    psp_auth_id      TEXT NOT NULL DEFAULT '',
    status           TEXT NOT NULL DEFAULT 'PENDING',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX ON authorizations (trip_id);

CREATE TABLE ledger_entries (
    id           TEXT PRIMARY KEY,
    trip_id      TEXT NOT NULL,
    type         TEXT NOT NULL,
    amount_minor BIGINT NOT NULL,
    currency     TEXT NOT NULL DEFAULT 'USD',
    reference    TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX ON ledger_entries (trip_id);
CREATE INDEX ON ledger_entries (type);

CREATE TABLE idempotency_keys (
    key         TEXT PRIMARY KEY,
    status_code INTEGER,
    headers     JSONB DEFAULT '{}',
    body        BYTEA,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    expires_at  TIMESTAMPTZ
);
