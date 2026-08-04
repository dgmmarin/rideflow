// Package ports defines the driven ports the trip app layer depends on.
package ports

import (
	"context"
	"time"

	"rideflow.io/trip/internal/domain"
)

// Clock provides the current UTC time.
type Clock interface {
	Now() time.Time
}

// IDGen generates new unique string IDs (UUIDv7).
type IDGen interface {
	New() string
}

// TripRepository persists trips and their event logs.
type TripRepository interface {
	Create(ctx context.Context, t *domain.Trip) error
	Update(ctx context.Context, t *domain.Trip) error
	FindByID(ctx context.Context, id string) (*domain.Trip, error)
	AppendEvent(ctx context.Context, e *domain.TripEvent) error
	ListEvents(ctx context.Context, tripID string) ([]*domain.TripEvent, error)
}

// QuoteInfo is what the trip service needs from the pricing service.
type QuoteInfo struct {
	ID          string
	ProductType string
	Fare        domain.Money
	DistanceM   int64
	DurationS   int64
}

// PricingClient validates quotes and computes fares via the pricing service.
type PricingClient interface {
	// GetQuote returns ErrQuoteInvalid if the quote does not exist or has expired.
	GetQuote(ctx context.Context, quoteID string) (*QuoteInfo, error)
	// GetFinalFare returns the final fare for actual trip metrics (US-057–059).
	GetFinalFare(ctx context.Context, quoteID string, distanceM, durationS int64) (domain.Money, error)
}

// EventPublisher publishes domain events to the message bus.
type EventPublisher interface {
	Publish(ctx context.Context, subject string, payload []byte) error
}

// IdempotencyStore backs the idempotency middleware.
type IdempotencyStore interface {
	Get(ctx context.Context, key string) (*IdempotencyRecord, error)
	Set(ctx context.Context, key string, rec *IdempotencyRecord, ttl time.Duration) error
}

// IdempotencyRecord mirrors idempotency.Record to avoid an import cycle.
type IdempotencyRecord struct {
	StatusCode int
	Headers    map[string][]string
	Body       []byte
}
