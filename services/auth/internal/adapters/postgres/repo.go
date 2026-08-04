// Package postgres provides pgx-backed implementations of the auth port interfaces.
package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"rideflow.io/auth/internal/domain"
	"rideflow.io/auth/internal/ports"
)

var ErrNotFound = errors.New("not found")

// ---- ChallengeRepo --------------------------------------------------------

type ChallengeRepo struct{ pool *pgxpool.Pool }

func NewChallengeRepo(p *pgxpool.Pool) *ChallengeRepo { return &ChallengeRepo{pool: p} }

func (r *ChallengeRepo) Create(ctx context.Context, c *domain.OTPChallenge) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO otp_challenges (id, phone, code_hash, attempts, expires_at, consumed)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		c.ID, c.Phone, c.CodeHash, c.Attempts, c.ExpiresAt, c.Consumed,
	)
	return err
}

func (r *ChallengeRepo) FindByID(ctx context.Context, id string) (*domain.OTPChallenge, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id, phone, code_hash, attempts, expires_at, consumed
		FROM otp_challenges WHERE id = $1`, id)

	var c domain.OTPChallenge
	err := row.Scan(&c.ID, &c.Phone, &c.CodeHash, &c.Attempts, &c.ExpiresAt, &c.Consumed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan challenge: %w", err)
	}
	return &c, nil
}

func (r *ChallengeRepo) IncrementAttempts(ctx context.Context, id string) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE otp_challenges SET attempts = attempts + 1 WHERE id = $1`, id)
	return err
}

func (r *ChallengeRepo) Consume(ctx context.Context, id string) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE otp_challenges SET consumed = true WHERE id = $1`, id)
	return err
}

// ---- SessionRepo ----------------------------------------------------------

type SessionRepo struct{ pool *pgxpool.Pool }

func NewSessionRepo(p *pgxpool.Pool) *SessionRepo { return &SessionRepo{pool: p} }

func (r *SessionRepo) Create(ctx context.Context, s *ports.Session) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO sessions (id, user_id, role, refresh_token, expires_at)
		VALUES ($1, $2, $3, $4, $5)`,
		s.ID, s.UserID, s.Role, s.RefreshToken, s.ExpiresAt,
	)
	return err
}

func (r *SessionRepo) FindByRefreshToken(ctx context.Context, token string) (*ports.Session, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id, user_id, role, refresh_token, expires_at, revoked
		FROM sessions WHERE refresh_token = $1`, token)

	var s ports.Session
	err := row.Scan(&s.ID, &s.UserID, &s.Role, &s.RefreshToken, &s.ExpiresAt, &s.Revoked)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan session: %w", err)
	}
	return &s, nil
}

func (r *SessionRepo) Revoke(ctx context.Context, sessionID string) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE sessions SET revoked = true WHERE id = $1`, sessionID)
	return err
}

// ---- OTPRateLimiter -------------------------------------------------------

const (
	otpRateLimit  = 5               // max OTP requests per phone
	otpRateWindow = "10 minutes"    // within this rolling window
)

// OTPRateLimiterDB implements ports.OTPRateLimiter using the otp_challenges table.
type OTPRateLimiterDB struct{ pool *pgxpool.Pool }

func NewOTPRateLimiter(p *pgxpool.Pool) *OTPRateLimiterDB { return &OTPRateLimiterDB{pool: p} }

func (r *OTPRateLimiterDB) Allow(ctx context.Context, phone string) (bool, error) {
	var count int
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM otp_challenges
		WHERE phone = $1
		  AND created_at > NOW() - INTERVAL '`+otpRateWindow+`'`,
		phone,
	).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("rate-limit query: %w", err)
	}
	return count < otpRateLimit, nil
}

// ---- UserRepo -------------------------------------------------------------

type UserRepo struct {
	pool  *pgxpool.Pool
	ids   ports.IDGen
	clock ports.Clock
}

func NewUserRepo(p *pgxpool.Pool, ids ports.IDGen, clock ports.Clock) *UserRepo {
	return &UserRepo{pool: p, ids: ids, clock: clock}
}

func (r *UserRepo) FindOrCreate(ctx context.Context, phone string) (*ports.UserRecord, bool, error) {
	// Try to find first.
	row := r.pool.QueryRow(ctx,
		`SELECT id, phone, role FROM users WHERE phone = $1`, phone)
	var u ports.UserRecord
	err := row.Scan(&u.ID, &u.Phone, &u.Role)
	if err == nil {
		return &u, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, false, fmt.Errorf("find user: %w", err)
	}

	// Create with default role=rider.
	u = ports.UserRecord{ID: r.ids.New(), Phone: phone, Role: "rider"}
	_, err = r.pool.Exec(ctx,
		`INSERT INTO users (id, phone, role, created_at) VALUES ($1, $2, $3, $4)
		 ON CONFLICT (phone) DO NOTHING`,
		u.ID, u.Phone, u.Role, r.clock.Now(),
	)
	if err != nil {
		return nil, false, fmt.Errorf("create user: %w", err)
	}
	// Re-fetch in case of race (ON CONFLICT DO NOTHING means another row may exist).
	row = r.pool.QueryRow(ctx,
		`SELECT id, phone, role FROM users WHERE phone = $1`, phone)
	if scanErr := row.Scan(&u.ID, &u.Phone, &u.Role); scanErr != nil {
		return nil, false, fmt.Errorf("re-fetch user: %w", scanErr)
	}
	return &u, true, nil
}
