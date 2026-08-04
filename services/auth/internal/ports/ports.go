// Package ports defines the interfaces (driven/driving) that the app layer depends on.
// Adapters in adapters/ implement these; domain knows nothing about them.
package ports

import (
	"context"
	"time"

	"rideflow.io/auth/internal/domain"
)

// Clock provides the current time. Inject so tests can control "now".
type Clock interface {
	Now() time.Time
}

// IDGen generates new unique string IDs (UUIDv7).
type IDGen interface {
	New() string
}

// OTPCodeGen generates a random 6-digit OTP code.
type OTPCodeGen interface {
	Generate() string
}

// SMSProvider dispatches an OTP code to a phone number.
type SMSProvider interface {
	SendOTP(ctx context.Context, phone, code string) error
}

// ChallengeRepository persists OTP challenges.
type ChallengeRepository interface {
	Create(ctx context.Context, c *domain.OTPChallenge) error
	FindByID(ctx context.Context, id string) (*domain.OTPChallenge, error)
	IncrementAttempts(ctx context.Context, id string) error
	Consume(ctx context.Context, id string) error
}

// Session represents a live refresh-token record.
type Session struct {
	ID           string
	UserID       string
	Role         string // rider | driver | admin — denormalized to avoid a User lookup on refresh
	RefreshToken string
	ExpiresAt    time.Time
	Revoked      bool
}

// SessionRepository persists refresh sessions.
type SessionRepository interface {
	Create(ctx context.Context, s *Session) error
	FindByRefreshToken(ctx context.Context, token string) (*Session, error)
	Revoke(ctx context.Context, sessionID string) error
}

// UserRecord is the minimal user data auth needs.
type UserRecord struct {
	ID    string
	Phone string
	Role  string // rider | driver | admin
}

// UserRepository looks up or provisions users by phone.
type UserRepository interface {
	// FindOrCreate returns the existing user for phone, or creates one with role=rider.
	// The bool is true when the user was newly created.
	FindOrCreate(ctx context.Context, phone string) (*UserRecord, bool, error)
}

// TokenIssuer signs access JWTs and mints refresh tokens.
type TokenIssuer interface {
	Issue(userID, role string) (*domain.TokenPair, error)
	// ParseClaims verifies an access token and returns userID and role.
	ParseClaims(accessToken string) (userID, role string, err error)
}

// EventPublisher publishes domain events to the message bus.
type EventPublisher interface {
	Publish(ctx context.Context, subject string, payload []byte) error
}

// OTPRateLimiter enforces per-phone OTP request limits (US-012).
type OTPRateLimiter interface {
	// Allow returns true if the phone may request another OTP.
	// Implementations count challenges created within window and compare against limit.
	Allow(ctx context.Context, phone string) (bool, error)
}
