// Package http wires chi routes to the MatchingService use-cases.
package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"rideflow.io/matching/internal/domain"
)

// MatchingSvc is the subset of app.MatchingService the handler needs.
type MatchingSvc interface {
	AcceptOffer(ctx context.Context, tripID, driverID string) error
	DeclineOffer(ctx context.Context, tripID, driverID string) error
}

// Handler holds the HTTP-layer dependencies.
type Handler struct{ svc MatchingSvc }

func NewHandler(svc MatchingSvc) *Handler { return &Handler{svc: svc} }

func (h *Handler) Healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Accept handles POST /v1/trips/{id}/accept (US-020).
func (h *Handler) Accept(w http.ResponseWriter, r *http.Request) {
	driverID := r.Header.Get("X-User-ID")
	if driverID == "" {
		writeError(w, http.StatusUnauthorized, "missing X-User-ID")
		return
	}
	tripID := r.PathValue("id")
	if err := h.svc.AcceptOffer(r.Context(), tripID, driverID); err != nil {
		switch {
		case errors.Is(err, domain.ErrOfferNotFound):
			writeError(w, http.StatusNotFound, "no active offer for this trip")
		case errors.Is(err, domain.ErrNotOffered):
			writeError(w, http.StatusForbidden, "offer not addressed to this driver")
		case errors.Is(err, domain.ErrAlreadyClaimed):
			writeError(w, http.StatusConflict, "trip already matched to another driver")
		default:
			writeError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "matched"})
}

// Decline handles POST /v1/trips/{id}/decline (US-032).
func (h *Handler) Decline(w http.ResponseWriter, r *http.Request) {
	driverID := r.Header.Get("X-User-ID")
	if driverID == "" {
		writeError(w, http.StatusUnauthorized, "missing X-User-ID")
		return
	}
	tripID := r.PathValue("id")
	if err := h.svc.DeclineOffer(r.Context(), tripID, driverID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "declined"})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{
		"code":    httpStatusErrCode(code),
		"message": msg,
	})
}

func httpStatusErrCode(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "validation_error"
	case http.StatusUnauthorized:
		return "unauthorized"
	case http.StatusForbidden:
		return "forbidden"
	case http.StatusNotFound:
		return "not_found"
	case http.StatusConflict:
		return "conflict"
	case http.StatusGone:
		return "gone"
	case http.StatusTooManyRequests:
		return "rate_limited"
	default:
		return "internal_error"
	}
}
