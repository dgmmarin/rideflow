// Package redis implements ports.QuoteRepository backed by Redis with per-quote TTL.
package redis

import (
	"context"
	"encoding/json"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"rideflow.io/pricing/internal/domain"
)

const quoteKeyPrefix = "quote:"

// QuoteRepo stores quotes in Redis with an expiry matching the quote's TTL.
type QuoteRepo struct{ rdb *goredis.Client }

func NewQuoteRepo(rdb *goredis.Client) *QuoteRepo { return &QuoteRepo{rdb: rdb} }

func (r *QuoteRepo) Save(ctx context.Context, q *domain.Quote, ttl time.Duration) error {
	b, err := json.Marshal(q)
	if err != nil {
		return err
	}
	return r.rdb.Set(ctx, quoteKeyPrefix+q.ID, b, ttl).Err()
}

func (r *QuoteRepo) FindByID(ctx context.Context, id string) (*domain.Quote, error) {
	raw, err := r.rdb.Get(ctx, quoteKeyPrefix+id).Bytes()
	if err == goredis.Nil {
		return nil, domain.ErrQuoteNotFound
	}
	if err != nil {
		return nil, err
	}
	var q domain.Quote
	if err := json.Unmarshal(raw, &q); err != nil {
		return nil, err
	}
	return &q, nil
}
