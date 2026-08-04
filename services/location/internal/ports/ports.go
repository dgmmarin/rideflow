// Package ports defines the driven ports the location app layer depends on.
package ports

import (
	"context"
	"time"

	"rideflow.io/location/internal/domain"
)

// Clock provides the current UTC time.
type Clock interface {
	Now() time.Time
}

// DriverPositionEvent is an ephemeral live-position update for relay to riders
// (ADR-006). Published to the core-NATS subject location.driver.<DriverID>.
type DriverPositionEvent struct {
	DriverID string
	Lat      float64
	Lng      float64
	At       time.Time
}

// PositionPublisher publishes live driver positions. Implemented by a core-NATS
// adapter; fire-and-forget (at-most-once is fine for ephemeral positions).
type PositionPublisher interface {
	PublishPosition(ctx context.Context, ev DriverPositionEvent) error
}

// NearbyCandidate is a driver returned by a geospatial query.
type NearbyCandidate struct {
	DriverID   string
	Lat        float64
	Lon        float64
	DistanceKm float64
}

// LocationStore is the driven port for driver presence and position data.
// The backing store is Redis (ephemeral by design — no Postgres).
type LocationStore interface {
	// GoOnline adds the driver to the geo set and records their online status key with ttl.
	GoOnline(ctx context.Context, pos *domain.DriverPosition, ttl time.Duration) error

	// UpdatePosition moves the driver's geo entry and refreshes the TTL on their online key.
	// Returns an error if the driver is not currently online.
	UpdatePosition(ctx context.Context, driverID string, lat, lon float64, ttl time.Duration) error

	// GoOffline removes the driver from the geo set and deletes their online key.
	// Idempotent: silently succeeds if already offline.
	GoOffline(ctx context.Context, driverID string) error

	// NearbyDrivers returns drivers within radiusKm of the given point who are currently
	// online (online key still alive) and belong to the given product type.
	NearbyDrivers(ctx context.Context, lat, lon float64, radiusKm float64, pt domain.ProductType) ([]NearbyCandidate, error)
}
