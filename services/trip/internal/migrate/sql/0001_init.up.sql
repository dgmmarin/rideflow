CREATE TABLE trips (
    id           TEXT        PRIMARY KEY,
    rider_id     TEXT        NOT NULL,
    driver_id    TEXT,
    state        TEXT        NOT NULL,
    pickup_lat   DOUBLE PRECISION NOT NULL,
    pickup_lng   DOUBLE PRECISION NOT NULL,
    dropoff_lat  DOUBLE PRECISION NOT NULL,
    dropoff_lng  DOUBLE PRECISION NOT NULL,
    product_type TEXT        NOT NULL,
    quote_id     TEXT        NOT NULL,
    fare_minor   BIGINT      NOT NULL DEFAULT 0,
    currency     TEXT        NOT NULL DEFAULT 'USD',
    requested_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE trip_events (
    id      TEXT        PRIMARY KEY,
    trip_id TEXT        NOT NULL REFERENCES trips(id),
    type    TEXT        NOT NULL,
    payload JSONB       NOT NULL DEFAULT '{}',
    at      TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_trip_events_trip_id ON trip_events(trip_id);

CREATE TABLE idempotency_keys (
    key         TEXT        PRIMARY KEY,
    status_code INTEGER     NOT NULL,
    headers     JSONB       NOT NULL DEFAULT '{}',
    body        BYTEA       NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at  TIMESTAMPTZ NOT NULL
);
