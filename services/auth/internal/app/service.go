// Package app contains the auth use-cases (orchestration layer).
// It depends on domain and ports, but not on any adapter or framework.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"rideflow.io/auth/internal/domain"
	"rideflow.io/auth/internal/ports"
)

// Deps groups all port dependencies for AuthService.
type Deps struct {
	Challenges  ports.ChallengeRepository
	Sessions    ports.SessionRepository
	Users       ports.UserRepository
	Tokens      ports.TokenIssuer
	SMS         ports.SMSProvider
	Events      ports.EventPublisher // may be nil in tests
	RateLimiter ports.OTPRateLimiter // may be nil (no limiting)
	Clock       ports.Clock
	IDs         ports.IDGen
	CodeGen     ports.OTPCodeGen
}

// AuthService implements the auth use-cases.
type AuthService struct {
	d Deps
}

func NewAuthService(d Deps) *AuthService { return &AuthService{d: d} }

// --- RequestOTP (US-008) ---

type RequestOTPResult struct {
	ChallengeID string
	ExpiresAt   time.Time
}

// RequestOTP generates and dispatches an OTP to the given phone number.
func (s *AuthService) RequestOTP(ctx context.Context, phone string) (*RequestOTPResult, error) {
	if s.d.RateLimiter != nil {
		ok, err := s.d.RateLimiter.Allow(ctx, phone)
		if err != nil {
			return nil, fmt.Errorf("rate-limiter: %w", err)
		}
		if !ok {
			return nil, ErrRateLimited
		}
	}

	code := s.d.CodeGen.Generate()
	id := s.d.IDs.New()
	now := s.d.Clock.Now()

	challenge, err := domain.NewOTPChallenge(id, phone, code, now)
	if err != nil {
		return nil, fmt.Errorf("build challenge: %w", err)
	}

	if err := s.d.Challenges.Create(ctx, challenge); err != nil {
		return nil, fmt.Errorf("store challenge: %w", err)
	}

	// SMS is a side-effect; failure here fails the whole request.
	if err := s.d.SMS.SendOTP(ctx, phone, code); err != nil {
		return nil, fmt.Errorf("send otp: %w", err)
	}

	return &RequestOTPResult{
		ChallengeID: id,
		ExpiresAt:   challenge.ExpiresAt,
	}, nil
}

// --- VerifyOTP (US-009) ---

type VerifyOTPResult struct {
	Tokens    *domain.TokenPair
	IsNewUser bool
}

// VerifyOTP checks the code, issues tokens, and provisions the user if first login.
func (s *AuthService) VerifyOTP(ctx context.Context, challengeID, code string) (*VerifyOTPResult, error) {
	now := s.d.Clock.Now()

	challenge, err := s.d.Challenges.FindByID(ctx, challengeID)
	if err != nil {
		return nil, fmt.Errorf("find challenge: %w", err)
	}

	if verr := challenge.Verify(code, now); verr != nil {
		if errors.Is(verr, domain.ErrInvalidCode) {
			_ = s.d.Challenges.IncrementAttempts(ctx, challengeID)
		}
		return nil, verr // propagate sentinel for HTTP mapping
	}

	if err := s.d.Challenges.Consume(ctx, challengeID); err != nil {
		return nil, fmt.Errorf("consume challenge: %w", err)
	}

	user, created, err := s.d.Users.FindOrCreate(ctx, challenge.Phone)
	if err != nil {
		return nil, fmt.Errorf("find or create user: %w", err)
	}

	if created && s.d.Events != nil {
		payload, _ := json.Marshal(map[string]string{
			"user_id": user.ID,
			"phone":   user.Phone,
			"role":    user.Role,
		})
		_ = s.d.Events.Publish(ctx, "auth.user.registered", payload)
	}

	tokens, err := s.d.Tokens.Issue(user.ID, user.Role)
	if err != nil {
		return nil, fmt.Errorf("issue tokens: %w", err)
	}

	session := &ports.Session{
		ID:           s.d.IDs.New(),
		UserID:       user.ID,
		Role:         user.Role,
		RefreshToken: tokens.RefreshToken,
		ExpiresAt:    now.Add(30 * 24 * time.Hour),
	}
	if err := s.d.Sessions.Create(ctx, session); err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}

	return &VerifyOTPResult{Tokens: tokens, IsNewUser: created}, nil
}

// --- RefreshToken (US-010) ---

type RefreshResult struct {
	Tokens *domain.TokenPair
}

// RefreshToken rotates the refresh token and issues a new token pair.
func (s *AuthService) RefreshToken(ctx context.Context, refreshToken string) (*RefreshResult, error) {
	now := s.d.Clock.Now()

	session, err := s.d.Sessions.FindByRefreshToken(ctx, refreshToken)
	if err != nil {
		return nil, fmt.Errorf("find session: %w", err)
	}
	if session.Revoked {
		return nil, ErrSessionRevoked
	}
	if now.After(session.ExpiresAt) {
		return nil, ErrSessionExpired
	}

	tokens, err := s.d.Tokens.Issue(session.UserID, session.Role)
	if err != nil {
		return nil, fmt.Errorf("issue tokens: %w", err)
	}

	// Revoke old session, create new one.
	if err := s.d.Sessions.Revoke(ctx, session.ID); err != nil {
		return nil, fmt.Errorf("revoke session: %w", err)
	}
	newSession := &ports.Session{
		ID:           s.d.IDs.New(),
		UserID:       session.UserID,
		Role:         session.Role,
		RefreshToken: tokens.RefreshToken,
		ExpiresAt:    now.Add(30 * 24 * time.Hour),
	}
	if err := s.d.Sessions.Create(ctx, newSession); err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}

	return &RefreshResult{Tokens: tokens}, nil
}

// --- Logout (US-011) ---

// Logout revokes the session associated with the given refresh token.
func (s *AuthService) Logout(ctx context.Context, refreshToken string) error {
	session, err := s.d.Sessions.FindByRefreshToken(ctx, refreshToken)
	if err != nil {
		return fmt.Errorf("find session: %w", err)
	}
	return s.d.Sessions.Revoke(ctx, session.ID)
}

// Sentinel errors used by the app layer (mapped to HTTP codes by the handler).
var (
	ErrSessionRevoked = errors.New("session revoked")
	ErrSessionExpired = errors.New("session expired")
	ErrRateLimited    = errors.New("too many OTP requests for this phone")
)
