// Package ports defines the user-service driven ports (interfaces).
package ports

import (
	"context"
	"time"

	"rideflow.io/user/internal/domain"
)

// Clock provides current UTC time.
type Clock interface{ Now() time.Time }

// IDGen generates UUIDv7 identifiers.
type IDGen interface{ New() string }

// ProfileRepository stores and retrieves user profiles.
type ProfileRepository interface {
	FindByID(ctx context.Context, id string) (*domain.Profile, error)
	Update(ctx context.Context, p *domain.Profile) error
	// Create is called by auth-service provisioning via UserRegistered event.
	Create(ctx context.Context, p *domain.Profile) error
}

// DriverRepository stores driver profiles and vehicles.
type DriverRepository interface {
	FindByProfileID(ctx context.Context, profileID string) (*domain.DriverProfile, error)
	CreateDriver(ctx context.Context, dp *domain.DriverProfile) error
	UpdateDriver(ctx context.Context, dp *domain.DriverProfile) error

	FindVehiclesByDriver(ctx context.Context, driverID string) ([]*domain.Vehicle, error)
	FindVehicleByID(ctx context.Context, id string) (*domain.Vehicle, error)
	CreateVehicle(ctx context.Context, v *domain.Vehicle) error
	UpdateVehicle(ctx context.Context, v *domain.Vehicle) error
}

// DocumentRepository manages driver compliance documents.
type DocumentRepository interface {
	Upsert(ctx context.Context, d *domain.Document) error
	FindByID(ctx context.Context, id string) (*domain.Document, error)
	UpdateStatus(ctx context.Context, id string, status domain.DocumentStatus, reviewedBy string, reviewedAt time.Time) error
	ListByDriver(ctx context.Context, driverID string) ([]*domain.Document, error)
}

// EventPublisher publishes domain events to the message bus.
type EventPublisher interface {
	Publish(ctx context.Context, subject string, payload []byte) error
}
