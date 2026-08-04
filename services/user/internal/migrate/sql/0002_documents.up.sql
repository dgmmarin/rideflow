CREATE TABLE driver_documents (
    id          TEXT        PRIMARY KEY,
    driver_id   TEXT        NOT NULL,
    type        TEXT        NOT NULL,     -- e.g. "license", "registration", "insurance"
    file_url    TEXT        NOT NULL,
    status      TEXT        NOT NULL DEFAULT 'pending', -- pending | approved | rejected | expired
    expires_at  TIMESTAMPTZ,
    reviewed_by TEXT,
    reviewed_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL,
    UNIQUE (driver_id, type)
);

CREATE INDEX idx_driver_documents_driver_id ON driver_documents (driver_id);
