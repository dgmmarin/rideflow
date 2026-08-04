package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"rideflow.io/auth/internal/domain"
)

var baseTime = time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)

func newChallenge(t *testing.T, code string) *domain.OTPChallenge {
	t.Helper()
	c, err := domain.NewOTPChallenge("chal-1", "+15551230000", code, baseTime)
	require.NoError(t, err)
	return c
}

func TestOTPChallenge_Verify(t *testing.T) {
	tests := []struct {
		name    string
		setup   func() *domain.OTPChallenge
		code    string
		now     time.Time
		wantErr error
	}{
		{
			name:    "correct code returns nil",
			setup:   func() *domain.OTPChallenge { return newChallenge(t, "482913") },
			code:    "482913",
			now:     baseTime,
			wantErr: nil,
		},
		{
			name:    "wrong code returns ErrInvalidCode",
			setup:   func() *domain.OTPChallenge { return newChallenge(t, "482913") },
			code:    "000000",
			now:     baseTime,
			wantErr: domain.ErrInvalidCode,
		},
		{
			name:    "expired challenge returns ErrExpired",
			setup:   func() *domain.OTPChallenge { return newChallenge(t, "482913") },
			code:    "482913",
			now:     baseTime.Add(11 * time.Minute), // past the 10-min TTL
			wantErr: domain.ErrExpired,
		},
		{
			name: "exhausted challenge returns ErrExhausted",
			setup: func() *domain.OTPChallenge {
				c := newChallenge(t, "482913")
				c.Attempts = domain.MaxAttempts
				return c
			},
			code:    "482913",
			now:     baseTime,
			wantErr: domain.ErrExhausted,
		},
		{
			name: "consumed challenge returns ErrExhausted",
			setup: func() *domain.OTPChallenge {
				c := newChallenge(t, "482913")
				c.Consumed = true
				return c
			},
			code:    "482913",
			now:     baseTime,
			wantErr: domain.ErrExhausted,
		},
		{
			name: "attempt just below max still verifies",
			setup: func() *domain.OTPChallenge {
				c := newChallenge(t, "111111")
				c.Attempts = domain.MaxAttempts - 1
				return c
			},
			code:    "111111",
			now:     baseTime,
			wantErr: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.setup()
			err := c.Verify(tc.code, tc.now)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestNewOTPChallenge_ExpiresCorrectly(t *testing.T) {
	c, err := domain.NewOTPChallenge("x", "+1555", "123456", baseTime)
	require.NoError(t, err)
	require.Equal(t, baseTime.Add(domain.OTPTTL), c.ExpiresAt)
}
