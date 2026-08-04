package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"rideflow.io/auth/internal/app"
	"rideflow.io/auth/internal/domain"
	authhttp "rideflow.io/auth/internal/adapters/http"
)

// ---- test doubles ----------------------------------------------------------

type stubSvc struct {
	requestOTPFn  func(ctx context.Context, phone string) (*app.RequestOTPResult, error)
	verifyOTPFn   func(ctx context.Context, id, code string) (*app.VerifyOTPResult, error)
	refreshFn     func(ctx context.Context, token string) (*app.RefreshResult, error)
	logoutFn      func(ctx context.Context, token string) error
}

func (s *stubSvc) RequestOTP(ctx context.Context, phone string) (*app.RequestOTPResult, error) {
	return s.requestOTPFn(ctx, phone)
}
func (s *stubSvc) VerifyOTP(ctx context.Context, id, code string) (*app.VerifyOTPResult, error) {
	return s.verifyOTPFn(ctx, id, code)
}
func (s *stubSvc) RefreshToken(ctx context.Context, token string) (*app.RefreshResult, error) {
	return s.refreshFn(ctx, token)
}
func (s *stubSvc) Logout(ctx context.Context, token string) error { return s.logoutFn(ctx, token) }

type alwaysReady struct{}

func (alwaysReady) Ready(_ context.Context) error { return nil }

func newHandler(svc authhttp.AuthService) (*authhttp.Handler, *httptest.Server) {
	h := authhttp.NewHandler(svc, alwaysReady{})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.Healthz)
	mux.HandleFunc("GET /readyz", h.Readyz)
	mux.HandleFunc("POST /v1/auth/otp", h.RequestOTP)
	mux.HandleFunc("POST /v1/auth/verify", h.VerifyOTP)
	mux.HandleFunc("POST /v1/auth/refresh", h.RefreshToken)
	mux.HandleFunc("POST /v1/auth/logout", h.Logout)
	srv := httptest.NewServer(mux)
	return h, srv
}

// ---- tests -----------------------------------------------------------------

func TestRequestOTP_Returns202(t *testing.T) {
	expiresAt := time.Date(2024, 1, 1, 12, 10, 0, 0, time.UTC)
	svc := &stubSvc{
		requestOTPFn: func(_ context.Context, phone string) (*app.RequestOTPResult, error) {
			return &app.RequestOTPResult{ChallengeID: "chal-123", ExpiresAt: expiresAt}, nil
		},
	}
	_, srv := newHandler(svc)
	defer srv.Close()

	body := bytes.NewBufferString(`{"phone":"+15551230000"}`)
	resp, err := http.Post(srv.URL+"/v1/auth/otp", "application/json", body)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusAccepted, resp.StatusCode)
	var got map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
	assert.Equal(t, "chal-123", got["challenge_id"])
}

func TestVerifyOTP_CorrectCode_Returns200(t *testing.T) {
	svc := &stubSvc{
		verifyOTPFn: func(_ context.Context, _, _ string) (*app.VerifyOTPResult, error) {
			return &app.VerifyOTPResult{
				Tokens: &domain.TokenPair{
					AccessToken:  "access.tok",
					RefreshToken: "refresh-tok",
					TokenType:    "Bearer",
					ExpiresIn:    900,
				},
			}, nil
		},
	}
	_, srv := newHandler(svc)
	defer srv.Close()

	body := bytes.NewBufferString(`{"challenge_id":"chal-1","code":"482913"}`)
	resp, err := http.Post(srv.URL+"/v1/auth/verify", "application/json", body)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	var got map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
	assert.Equal(t, "access.tok", got["access_token"])
	assert.Equal(t, "refresh-tok", got["refresh_token"])
}

func TestVerifyOTP_WrongCode_Returns401(t *testing.T) {
	svc := &stubSvc{
		verifyOTPFn: func(_ context.Context, _, _ string) (*app.VerifyOTPResult, error) {
			return nil, domain.ErrInvalidCode
		},
	}
	_, srv := newHandler(svc)
	defer srv.Close()

	body := bytes.NewBufferString(`{"challenge_id":"chal-1","code":"000000"}`)
	resp, err := http.Post(srv.URL+"/v1/auth/verify", "application/json", body)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestVerifyOTP_ExpiredChallenge_Returns410(t *testing.T) {
	svc := &stubSvc{
		verifyOTPFn: func(_ context.Context, _, _ string) (*app.VerifyOTPResult, error) {
			return nil, domain.ErrExpired
		},
	}
	_, srv := newHandler(svc)
	defer srv.Close()

	body := bytes.NewBufferString(`{"challenge_id":"chal-1","code":"482913"}`)
	resp, err := http.Post(srv.URL+"/v1/auth/verify", "application/json", body)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusGone, resp.StatusCode)
}

func TestHealthz_Returns200(t *testing.T) {
	_, srv := newHandler(&stubSvc{})
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/healthz")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}
