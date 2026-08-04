-- User service initial schema.

CREATE TABLE IF NOT EXISTS profiles (
    id           TEXT        PRIMARY KEY,
    display_name TEXT        NOT NULL DEFAULT '',
    phone        TEXT        UNIQUE NOT NULL,
    role         TEXT        NOT NULL DEFAULT 'rider',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS driver_profiles (
    profile_id TEXT PRIMARY KEY REFERENCES profiles (id),
    status     TEXT    NOT NULL DEFAULT 'pending',
    rating_avg NUMERIC(3,2)
);

CREATE TABLE IF NOT EXISTS vehicles (
    id           TEXT        PRIMARY KEY,
    driver_id    TEXT        NOT NULL REFERENCES driver_profiles (profile_id),
    plate        TEXT        NOT NULL,
    product_type TEXT        NOT NULL DEFAULT 'economy',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_vehicles_driver ON vehicles (driver_id);
