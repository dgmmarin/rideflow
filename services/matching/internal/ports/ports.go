// Package ports defines the driven ports for the matching service.
package ports

import (
	"context"
	"time"

	"github.com/google/uuid"
	"rideflow.io/matching/internal/domain"
)

// OfferStore persists and claims offers.
type OfferStore interface {
	Save(ctx context.Context, offer *domain.Offer, ttl time.Duration) error
	Load(ctx context.Context, tripID string) (*domain.Offer, error)
	Delete(ctx context.Context, tripID string) error
	// Claim attempts an atomic single-winner SETNX. Returns true if this caller won.
	Claim(ctx context.Context, tripID, driverID string) (bool, error)
	// ClaimHolder returns the driver that has claimed (won) this trip, or "" if
	// unclaimed. Used to make accept retries and trip.requested redeliveries idempotent.
	ClaimHolder(ctx context.Context, tripID string) (string, error)

	// SetPending records the offer currently outstanding to a driver so it can be
	// replayed if the driver's SSE stream reconnects within the offer window.
	SetPending(ctx context.Context, n OfferNotification, ttl time.Duration) error
	// GetPending returns the driver's outstanding offer, or (nil, nil) if none.
	GetPending(ctx context.Context, driverID string) (*OfferNotification, error)
	// ClearPending removes a driver's outstanding offer (offer moved on / matched).
	ClearPending(ctx context.Context, driverID string) error
}

// TripClient calls the trip service internal APIs.
type TripClient interface {
	StartMatching(ctx context.Context, tripID string) error
	MatchTrip(ctx context.Context, tripID, driverID string) error
	NoDriversFound(ctx context.Context, tripID string) error
}

// Candidate is a nearby driver returned by the location service.
type Candidate struct {
	DriverID   string
	DistanceKm float64
}

// LocationClient queries the location service for nearby drivers.
type LocationClient interface {
	NearbyDrivers(ctx context.Context, lat, lng float64, radiusKm float64, productType string) ([]Candidate, error)
}

// RatingClient fetches driver reputation to gate matching (US-076).
type RatingClient interface {
	// MeetsThreshold returns true if the driver's reputation score qualifies for matching.
	MeetsThreshold(ctx context.Context, driverID string) (bool, error)
}

// OfferNotification is a real-time ride offer pushed to a driver (Phase 4a).
type OfferNotification struct {
	TripID      string
	DriverID    string
	PickupLat   float64
	PickupLng   float64
	ProductType string
	ExpiresAt   time.Time
}

// OfferPublisher pushes offers to drivers (core-NATS subject driver.offer.<id>).
// Fire-and-forget: a dropped push is recoverable, so its error does not fail matching.
type OfferPublisher interface {
	PublishOffer(ctx context.Context, n OfferNotification) error
}

// IDGen generates unique string IDs.
type IDGen interface {
	New() string
}

// Clock provides the current time.
type Clock interface {
	Now() time.Time
}

// RealClock is the production Clock.
type RealClock struct{}

func (RealClock) Now() time.Time { return time.Now().UTC() }

// UUIDv7Gen generates UUIDv7 IDs.
type UUIDv7Gen struct{}

func (UUIDv7Gen) New() string {
	id, _ := uuid.NewV7()
	return id.String()
}
