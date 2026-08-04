// Package ports defines driven ports for the payment service.
package ports

import (
	"context"
	"time"

	"github.com/google/uuid"
	"rideflow.io/payment/internal/domain"
)

// PaymentMethodRepo persists payment methods.
type PaymentMethodRepo interface {
	Create(ctx context.Context, m *domain.PaymentMethod) error
	FindByID(ctx context.Context, id string) (*domain.PaymentMethod, error)
	ListByUser(ctx context.Context, userID string) ([]*domain.PaymentMethod, error)
	SetDefault(ctx context.Context, userID, methodID string) error
	Delete(ctx context.Context, id, userID string) error
	DefaultForUser(ctx context.Context, userID string) (*domain.PaymentMethod, error)
}

// AuthorizationRepo persists pre-authorizations.
type AuthorizationRepo interface {
	Create(ctx context.Context, a *domain.Authorization) error
	FindByTripID(ctx context.Context, tripID string) (*domain.Authorization, error)
	UpdateStatus(ctx context.Context, id string, status domain.AuthStatus, pspAuthID string) error
}

// LedgerRepo appends and reads ledger entries.
type LedgerRepo interface {
	Append(ctx context.Context, e *domain.LedgerEntry) error
	ListByTrip(ctx context.Context, tripID string) ([]*domain.LedgerEntry, error)
}

// PSPClient is the driven port for the payment service provider.
type PSPClient interface {
	// Authorize pre-authorizes an amount on a token. Returns PSP auth ID.
	Authorize(ctx context.Context, token string, amount domain.Money, ref string) (string, error)
	// Capture settles a pre-authorization.
	Capture(ctx context.Context, pspAuthID string, amount domain.Money) (string, error)
	// Refund reverses a capture.
	Refund(ctx context.Context, pspTxID string, amount domain.Money) (string, error)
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
