package postgres

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	pkgidempotency "rideflow.io/pkg/idempotency"
)

// IdempotencyStore implements idempotency.Store backed by Postgres.
type IdempotencyStore struct{ pool *pgxpool.Pool }

func NewIdempotencyStore(pool *pgxpool.Pool) *IdempotencyStore {
	return &IdempotencyStore{pool: pool}
}

func (s *IdempotencyStore) Get(ctx context.Context, key string) (*pkgidempotency.Record, error) {
	var statusCode int
	var headersJSON []byte
	var body []byte
	err := s.pool.QueryRow(ctx, `
		SELECT status_code, headers, body FROM idempotency_keys
		WHERE key=$1 AND expires_at > NOW()`, key).
		Scan(&statusCode, &headersJSON, &body)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var headers http.Header
	_ = json.Unmarshal(headersJSON, &headers)
	return &pkgidempotency.Record{StatusCode: statusCode, Headers: headers, Body: body}, nil
}

func (s *IdempotencyStore) Set(ctx context.Context, key string, rec *pkgidempotency.Record, ttl time.Duration) error {
	headersJSON, _ := json.Marshal(rec.Headers)
	_, err := s.pool.Exec(ctx, `
		INSERT INTO idempotency_keys (key, status_code, headers, body, expires_at)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (key) DO NOTHING`,
		key, rec.StatusCode, headersJSON, rec.Body, time.Now().UTC().Add(ttl),
	)
	return err
}
