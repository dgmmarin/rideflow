package http_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"rideflow.io/auth/internal/app"
	"rideflow.io/auth/internal/domain"
	authhttp "rideflow.io/auth/internal/adapters/http"
	"rideflow.io/pkg/oapitest"
)

// specPath resolves the auth-service OpenAPI spec relative to this source file.
func specPath() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "../../../../../api/openapi/auth-service.yaml")
}

func newContractServer(svc authhttp.AuthService) *httptest.Server {
	h := authhttp.NewHandler(svc, alwaysReady{})
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/auth/otp", h.RequestOTP)
	mux.HandleFunc("POST /v1/auth/verify", h.VerifyOTP)
	mux.HandleFunc("POST /v1/auth/refresh", h.RefreshToken)
	mux.HandleFunc("POST /v1/auth/logout", h.Logout)
	return httptest.NewServer(mux)
}

// doPost sends a JSON POST to the test server at path and returns the response.
func doPost(t *testing.T, srv *httptest.Server, path, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, srv.URL+path, bytes.NewBufferString(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

// TestContract_RequestOTP_202 verifies the 202 response body from POST /auth/otp
// conforms to the auth-service OpenAPI spec.
func TestContract_RequestOTP_202(t *testing.T) {
	v := oapitest.New(t, specPath())
	srv := newContractServer(&stubSvc{
		requestOTPFn: func(_ context.Context, _ string) (*app.RequestOTPResult, error) {
			return &app.RequestOTPResult{
				ChallengeID: "chal-abc",
				ExpiresAt:   time.Now().Add(10 * time.Minute),
			}, nil
		},
	})
	defer srv.Close()

	resp := doPost(t, srv, "/v1/auth/otp", `{"phone":"+15551230000"}`)

	specReq, _ := http.NewRequest(http.MethodPost, v.URL("/auth/otp"), nil)
	v.ValidateResponse(t, specReq, resp)
}

// TestContract_VerifyOTP_200 verifies the 200 token response body.
func TestContract_VerifyOTP_200(t *testing.T) {
	v := oapitest.New(t, specPath())
	srv := newContractServer(&stubSvc{
		verifyOTPFn: func(_ context.Context, _, _ string) (*app.VerifyOTPResult, error) {
			return &app.VerifyOTPResult{
				Tokens: &domain.TokenPair{
					AccessToken:  "eyJhbGci.payload.sig",
					RefreshToken: "opaque-refresh-token",
					TokenType:    "Bearer",
					ExpiresIn:    900,
				},
			}, nil
		},
	})
	defer srv.Close()

	resp := doPost(t, srv, "/v1/auth/verify", `{"challenge_id":"chal-1","code":"482913"}`)

	specReq, _ := http.NewRequest(http.MethodPost, v.URL("/auth/verify"), nil)
	v.ValidateResponse(t, specReq, resp)
}

// TestContract_VerifyOTP_401 verifies the 401 error body for a wrong code.
func TestContract_VerifyOTP_401(t *testing.T) {
	v := oapitest.New(t, specPath())
	srv := newContractServer(&stubSvc{
		verifyOTPFn: func(_ context.Context, _, _ string) (*app.VerifyOTPResult, error) {
			return nil, domain.ErrInvalidCode
		},
	})
	defer srv.Close()

	resp := doPost(t, srv, "/v1/auth/verify", `{"challenge_id":"chal-1","code":"000000"}`)

	specReq, _ := http.NewRequest(http.MethodPost, v.URL("/auth/verify"), nil)
	v.ValidateResponse(t, specReq, resp)
}

// TestContract_RefreshToken_200 verifies the refresh response body.
func TestContract_RefreshToken_200(t *testing.T) {
	v := oapitest.New(t, specPath())
	srv := newContractServer(&stubSvc{
		refreshFn: func(_ context.Context, _ string) (*app.RefreshResult, error) {
			return &app.RefreshResult{
				Tokens: &domain.TokenPair{
					AccessToken:  "new.access.token",
					RefreshToken: "new-refresh-token",
					TokenType:    "Bearer",
					ExpiresIn:    900,
				},
			}, nil
		},
	})
	defer srv.Close()

	resp := doPost(t, srv, "/v1/auth/refresh", `{"refresh_token":"old-tok"}`)

	specReq, _ := http.NewRequest(http.MethodPost, v.URL("/auth/refresh"), nil)
	v.ValidateResponse(t, specReq, resp)
}
