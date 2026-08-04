// Package redis implements ports.WindowStore using Redis TTL keys.
package redis

import (
	"context"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

const keyPrefix = "rating:window:"

// WindowStore tracks open rating windows via Redis TTL keys.
type WindowStore struct{ rdb *goredis.Client }

func NewWindowStore(rdb *goredis.Client) *WindowStore { return &WindowStore{rdb: rdb} }

func (s *WindowStore) Open(ctx context.Context, tripID string, deadline time.Time) error {
	ttl := time.Until(deadline)
	if ttl <= 0 {
		return nil
	}
	return s.rdb.Set(ctx, keyPrefix+tripID, "1", ttl).Err()
}

func (s *WindowStore) IsOpen(ctx context.Context, tripID string) (bool, error) {
	n, err := s.rdb.Exists(ctx, keyPrefix+tripID).Result()
	return n > 0, err
}
