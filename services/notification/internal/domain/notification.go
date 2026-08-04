// Package domain holds notification domain types.
package domain

import (
	"errors"
	"time"
)

var (
	ErrTokenNotFound = errors.New("device token not found")
)

// DeviceToken associates a user's push token with their account.
type DeviceToken struct {
	ID        string
	UserID    string
	Token     string
	Platform  string // "ios" | "android"
	CreatedAt time.Time
}

// Notification is a push message to send.
type Notification struct {
	ID          string
	UserID      string
	Title       string
	Body        string
	Data        map[string]string
	IdempotentKey string // prevents duplicate sends (US-080)
	SentAt      *time.Time
	CreatedAt   time.Time
}
