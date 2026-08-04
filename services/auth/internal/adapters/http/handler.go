// Package http wires chi routes to the AuthService use-cases.
package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"rideflow.io/auth/internal/app"
	"rideflow.io/auth/internal/domain"
)

// AuthService is the subset of app.AuthService this handler needs.
type AuthService interface {
	RequestOTP(ctx context.Context, phone string) (*app.RequestOTPResult, error)
	VerifyOTP(ctx context.Context, challengeID, code string) (*app.VerifyOTPResult, error)
	RefreshToken(ctx context.Context, refreshToken string) (*app.RefreshResult, error)
	Logout(ctx context.Context, refreshToken string) error
}

// HealthChecker knows whether all dependencies are up.
type HealthChecker interface {
	Ready(ctx context.Context) error
}

// Handler holds the service and health checker.
type Handler struct {
	svc    AuthService
	health HealthChecker
}

func NewHandler(svc AuthService, health HealthChecker) *Handler {
	return &Handler{svc: svc, health: health}
}

// Healthz — liveness probe. Never checks dependencies.
func (h *Handler) Healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Readyz — readiness probe. Checks DB + NATS reachability.
func (h *Handler) Readyz(w http.ResponseWriter, r *http.Request) {
	if err := h.health.Ready(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "not ready", "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// RequestOTP handles POST /v1/auth/otp
func (h *Handler) RequestOTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Phone string `json:"phone"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Phone == "" {
		writeError(w, http.StatusBadRequest, "validation_error", "phone is required")
		return
	}

	res, err := h.svc.RequestOTP(r.Context(), req.Phone)
	if err != nil {
		if errors.Is(err, app.ErrRateLimited) {
			w.Header().Set("Retry-After", "60")
			writeError(w, http.StatusTooManyRequests, "rate_limited", "too many OTP requests — try again later")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"challenge_id": res.ChallengeID,
		"expires_at":   res.ExpiresAt.Format(time.RFC3339),
	})
}

// VerifyOTP handles POST /v1/auth/verify
func (h *Handler) VerifyOTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ChallengeID string `json:"challenge_id"`
		Code        string `json:"code"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.ChallengeID == "" || req.Code == "" {
		writeError(w, http.StatusBadRequest, "validation_error", "challenge_id and code are required")
		return
	}

	res, err := h.svc.VerifyOTP(r.Context(), req.ChallengeID, req.Code)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrInvalidCode):
			writeError(w, http.StatusUnauthorized, "invalid_code", "incorrect code")
		case errors.Is(err, domain.ErrExpired), errors.Is(err, domain.ErrExhausted):
			writeError(w, http.StatusGone, "challenge_expired", "challenge expired or exhausted")
		default:
			writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  res.Tokens.AccessToken,
		"refresh_token": res.Tokens.RefreshToken,
		"token_type":    res.Tokens.TokenType,
		"expires_in":    res.Tokens.ExpiresIn,
	})
}

// RefreshToken handles POST /v1/auth/refresh
func (h *Handler) RefreshToken(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.RefreshToken == "" {
		writeError(w, http.StatusBadRequest, "validation_error", "refresh_token is required")
		return
	}

	res, err := h.svc.RefreshToken(r.Context(), req.RefreshToken)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid_token", "invalid or expired refresh token")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  res.Tokens.AccessToken,
		"refresh_token": res.Tokens.RefreshToken,
		"token_type":    res.Tokens.TokenType,
		"expires_in":    res.Tokens.ExpiresIn,
	})
}

// Logout handles POST /v1/auth/logout
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.RefreshToken == "" {
		writeError(w, http.StatusBadRequest, "validation_error", "refresh_token is required")
		return
	}
	if err := h.svc.Logout(r.Context(), req.RefreshToken); err != nil {
		writeError(w, http.StatusUnauthorized, "invalid_token", "invalid session")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- helpers ---------------------------------------------------------------

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "validation_error", "invalid JSON")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError writes an Error body conforming to common.yaml#/components/schemas/Error.
func writeError(w http.ResponseWriter, httpCode int, errCode, msg string) {
	writeJSON(w, httpCode, map[string]any{
		"code":    errCode,
		"message": msg,
	})
}
