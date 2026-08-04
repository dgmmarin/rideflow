CREATE TABLE device_tokens (
    id         TEXT        PRIMARY KEY,
    user_id    TEXT        NOT NULL,
    token      TEXT        NOT NULL,
    platform   TEXT        NOT NULL DEFAULT 'android',
    created_at TIMESTAMPTZ NOT NULL,
    UNIQUE (user_id, token)
);

CREATE INDEX idx_device_tokens_user_id ON device_tokens (user_id);

CREATE TABLE sent_notifications (
    idempotent_key TEXT        PRIMARY KEY,
    user_id        TEXT        NOT NULL,
    title          TEXT        NOT NULL,
    body           TEXT        NOT NULL,
    sent_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
