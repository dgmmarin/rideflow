// Package domain contains the payment-service aggregates.
package domain

import (
	"errors"
	"time"
)

var (
	ErrPaymentMethodNotFound = errors.New("payment method not found")
	ErrNoDefaultMethod       = errors.New("no default payment method")
	ErrAuthorizationFailed   = errors.New("pre-authorization failed")
	ErrCaptureFailed         = errors.New("capture failed")
	ErrAlreadyCaptured       = errors.New("already captured")
	ErrRefundFailed          = errors.New("refund failed")
)

// PaymentMethod represents a tokenized card/wallet on file (US-060–062).
type PaymentMethod struct {
	ID        string
	UserID    string
	Token     string // PSP-side token, never raw card data
	Brand     string // "visa", "mastercard", etc.
	Last4     string
	IsDefault bool
	CreatedAt time.Time
}

// AuthStatus is the state of a pre-authorization.
type AuthStatus string

const (
	AuthPending   AuthStatus = "PENDING"
	AuthCaptured  AuthStatus = "CAPTURED"
	AuthRefunded  AuthStatus = "REFUNDED"
	AuthCancelled AuthStatus = "CANCELLED"
	AuthFailed    AuthStatus = "FAILED"
)

// Authorization is a PSP pre-auth hold linked to a trip (US-063).
type Authorization struct {
	ID              string
	TripID          string
	RiderID         string
	PaymentMethodID string
	AmountMinor     int64
	Currency        string
	PSPAuthID       string // PSP-side auth ID
	Status          AuthStatus
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// LedgerEntry is an immutable financial record (US-065).
type LedgerEntry struct {
	ID          string
	TripID      string
	Type        string // "pre_auth", "capture", "refund", "cancellation_fee", "driver_earning", "platform_fee"
	AmountMinor int64
	Currency    string
	Reference   string // PSP transaction ID or auth ID
	CreatedAt   time.Time
}

// Money is a currency amount.
type Money struct {
	AmountMinor int64
	Currency    string
}
