package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"rideflow.io/pkg/idempotency"
)

// IdempotencyStore is a Postgres-backed idempotency.Store.
// It requires the idempotency_records table (created by migration).
type IdempotencyStore struct{ pool *pgxpool.Pool }

func NewIdempotencyStore(p *pgxpool.Pool) *IdempotencyStore {
	return &IdempotencyStore{pool: p}
}

func (s *IdempotencyStore) Get(ctx context.Context, key string) (*idempotency.Record, error) {
	var data []byte
	err := s.pool.QueryRow(ctx,
		`SELECT payload FROM idempotency_records WHERE key = $1 AND expires_at > NOW()`,
		key,
	).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("idempotency get: %w", err)
	}
	var rec idempotency.Record
	if err := json.Unmarshal(data, &rec); err != nil {
		return nil, fmt.Errorf("idempotency unmarshal: %w", err)
	}
	return &rec, nil
}

func (s *IdempotencyStore) Set(ctx context.Context, key string, rec *idempotency.Record, ttl time.Duration) error {
	data, err := json.Marshal(rec)
	if err != nil {
		return fmt.Errorf("idempotency marshal: %w", err)
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO idempotency_records (key, payload, expires_at)
		VALUES ($1, $2, NOW() + $3::interval)
		ON CONFLICT (key) DO NOTHING`,
		key, data, ttl.String(),
	)
	return err
}
