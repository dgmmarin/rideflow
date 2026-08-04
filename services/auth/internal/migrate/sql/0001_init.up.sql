-- Auth service initial schema.

CREATE TABLE IF NOT EXISTS users (
    id         TEXT        PRIMARY KEY,
    phone      TEXT        UNIQUE NOT NULL,
    role       TEXT        NOT NULL DEFAULT 'rider',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS otp_challenges (
    id         TEXT        PRIMARY KEY,
    phone      TEXT        NOT NULL,
    code_hash  BYTEA       NOT NULL,
    attempts   INT         NOT NULL DEFAULT 0,
    expires_at TIMESTAMPTZ NOT NULL,
    consumed   BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_otp_challenges_phone ON otp_challenges (phone);

CREATE TABLE IF NOT EXISTS sessions (
    id            TEXT        PRIMARY KEY,
    user_id       TEXT        NOT NULL REFERENCES users (id),
    role          TEXT        NOT NULL DEFAULT 'rider',
    refresh_token TEXT        UNIQUE NOT NULL,
    expires_at    TIMESTAMPTZ NOT NULL,
    revoked       BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions (user_id);
