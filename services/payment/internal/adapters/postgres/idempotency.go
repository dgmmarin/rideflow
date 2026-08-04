package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	pkgidempotency "rideflow.io/pkg/idempotency"
)

func (s *IdempotencyStore) Get(ctx context.Context, key string) (*pkgidempotency.Record, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT status_code, headers, body FROM idempotency_keys WHERE key=$1 AND (expires_at IS NULL OR expires_at > NOW())`,
		key)
	var sc int
	var hdrsJSON []byte
	var body []byte
	if err := row.Scan(&sc, &hdrsJSON, &body); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	var hdrs map[string][]string
	_ = json.Unmarshal(hdrsJSON, &hdrs)
	return &pkgidempotency.Record{StatusCode: sc, Headers: hdrs, Body: body}, nil
}

func (s *IdempotencyStore) Set(ctx context.Context, key string, rec *pkgidempotency.Record, ttl time.Duration) error {
	hdrs, _ := json.Marshal(rec.Headers)
	expiresAt := time.Now().Add(ttl)
	_, err := s.pool.Exec(ctx,
		`INSERT INTO idempotency_keys (key, status_code, headers, body, expires_at)
		 VALUES ($1,$2,$3,$4,$5) ON CONFLICT (key) DO NOTHING`,
		key, rec.StatusCode, hdrs, rec.Body, expiresAt)
	return err
}
