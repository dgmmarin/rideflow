package domain

import (
	"errors"
	"time"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidCode = errors.New("invalid code")
	ErrExpired     = errors.New("challenge expired")
	ErrExhausted   = errors.New("max attempts reached")
)

const (
	MaxAttempts = 5
	OTPTTL      = 10 * time.Minute
)

// OTPChallenge is the aggregate for a phone verification request.
type OTPChallenge struct {
	ID        string
	Phone     string
	CodeHash  []byte // bcrypt hash of the 6-digit code
	Attempts  int
	ExpiresAt time.Time
	Consumed  bool
}

// NewOTPChallenge hashes the plaintext code and creates a challenge.
func NewOTPChallenge(id, phone, code string, now time.Time) (*OTPChallenge, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(code), bcrypt.MinCost)
	if err != nil {
		return nil, err
	}
	return &OTPChallenge{
		ID:        id,
		Phone:     phone,
		CodeHash:  hash,
		Attempts:  0,
		ExpiresAt: now.Add(OTPTTL),
		Consumed:  false,
	}, nil
}

// Verify checks the plaintext code against the stored hash.
// Returns ErrExpired, ErrExhausted, or ErrInvalidCode; nil on success.
// Does not mutate state — callers must persist the attempt count separately.
func (c *OTPChallenge) Verify(code string, now time.Time) error {
	if c.Consumed {
		return ErrExhausted
	}
	if now.After(c.ExpiresAt) {
		return ErrExpired
	}
	if c.Attempts >= MaxAttempts {
		return ErrExhausted
	}
	if err := bcrypt.CompareHashAndPassword(c.CodeHash, []byte(code)); err != nil {
		return ErrInvalidCode
	}
	return nil
}
