// Package ports defines driven ports for the rating service.
package ports

import (
	"context"
	"time"

	"github.com/google/uuid"
	"rideflow.io/rating/internal/domain"
)

// RatingRepository persists ratings.
type RatingRepository interface {
	Create(ctx context.Context, r *domain.Rating) error
	ExistsByTripAndRater(ctx context.Context, tripID, raterID string) (bool, error)
	ListByRatee(ctx context.Context, rateeID string, limit int) ([]*domain.Rating, error)
}

// WindowStore tracks open rating windows (Redis-backed, 24h TTL).
type WindowStore interface {
	// Open marks a trip's rating window as open until deadline.
	Open(ctx context.Context, tripID string, deadline time.Time) error
	// IsOpen returns true if the window is still open.
	IsOpen(ctx context.Context, tripID string) (bool, error)
}

// EventPublisher publishes domain events.
type EventPublisher interface {
	Publish(ctx context.Context, subject string, payload []byte) error
}

// IDGen generates unique IDs.
type IDGen interface {
	New() string
}

// Clock provides current time.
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
