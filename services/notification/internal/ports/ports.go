// Package ports defines driven ports for the notification service.
package ports

import (
	"context"
	"time"

	"github.com/google/uuid"
	"rideflow.io/notification/internal/domain"
)

// DeviceTokenRepo persists device tokens.
type DeviceTokenRepo interface {
	Upsert(ctx context.Context, t *domain.DeviceToken) error
	ListByUser(ctx context.Context, userID string) ([]*domain.DeviceToken, error)
}

// NotificationRepo provides idempotent notification logging.
type NotificationRepo interface {
	// MarkSent records that a notification was sent. Returns false if already sent (US-080).
	MarkSent(ctx context.Context, idempotentKey string, n *domain.Notification) (bool, error)
}

// PushClient sends push notifications to a device.
type PushClient interface {
	Send(ctx context.Context, token, platform, title, body string, data map[string]string) error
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
