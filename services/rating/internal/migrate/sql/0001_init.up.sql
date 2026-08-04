CREATE TABLE ratings (
    id         TEXT        PRIMARY KEY,
    trip_id    TEXT        NOT NULL,
    rater_id   TEXT        NOT NULL,
    ratee_id   TEXT        NOT NULL,
    score      INTEGER     NOT NULL CHECK (score BETWEEN 1 AND 5),
    comment    TEXT        NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL,
    UNIQUE (trip_id, rater_id)
);

CREATE INDEX idx_ratings_ratee_id ON ratings (ratee_id, created_at DESC);
