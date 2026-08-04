// Package ports defines the driven ports the pricing app layer depends on.
package ports

import (
	"context"
	"time"

	"rideflow.io/pricing/internal/domain"
)

// Clock provides the current UTC time.
type Clock interface {
	Now() time.Time
}

// IDGen generates new unique string IDs (UUIDv7).
type IDGen interface {
	New() string
}

// RouteMetrics is the result of a maps query for a pickup→dropoff pair.
type RouteMetrics struct {
	DistanceM int64
	DurationS int64
}

// MapsClient fetches route distance and duration from the maps provider.
type MapsClient interface {
	GetRoute(ctx context.Context, fromLat, fromLng, toLat, toLng float64) (*RouteMetrics, error)
}

// QuoteRepository persists quotes with a TTL (Redis-backed; ephemeral by design).
type QuoteRepository interface {
	Save(ctx context.Context, q *domain.Quote, ttl time.Duration) error
	FindByID(ctx context.Context, id string) (*domain.Quote, error)
}

// DemandEstimator returns the number of available drivers near a coordinate (US-054).
type DemandEstimator interface {
	NearbyDriverCount(ctx context.Context, lat, lng float64, productType string) (int, error)
}
