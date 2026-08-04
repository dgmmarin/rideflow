// Package http provides the HTTP handlers for the payment service.
package http

import (
	"context"
	"encoding/json"
	"net/http"

	"rideflow.io/payment/internal/domain"
)

// PaymentSvc is the subset of app.PaymentService the handler needs.
type PaymentSvc interface {
	AddPaymentMethod(ctx context.Context, userID, token, brand, last4 string) (*domain.PaymentMethod, error)
	ListPaymentMethods(ctx context.Context, userID string) ([]*domain.PaymentMethod, error)
	SetDefaultMethod(ctx context.Context, userID, methodID string) error
	RemoveMethod(ctx context.Context, userID, methodID string) error
	GetLedger(ctx context.Context, tripID string) ([]*domain.LedgerEntry, error)
}

// Handler holds all HTTP-layer dependencies.
type Handler struct{ svc PaymentSvc }

func NewHandler(svc PaymentSvc) *Handler { return &Handler{svc: svc} }

func (h *Handler) Healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// AddMethod handles POST /v1/me/payment-methods (US-060).
func (h *Handler) AddMethod(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "missing X-User-ID")
		return
	}
	var req struct {
		Token string `json:"token"`
		Brand string `json:"brand"`
		Last4 string `json:"last4"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Token == "" || req.Brand == "" || req.Last4 == "" {
		writeError(w, http.StatusBadRequest, "token, brand, and last4 are required")
		return
	}
	m, err := h.svc.AddPaymentMethod(r.Context(), userID, req.Token, req.Brand, req.Last4)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, methodToJSON(m))
}

// ListMethods handles GET /v1/me/payment-methods (US-061).
func (h *Handler) ListMethods(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "missing X-User-ID")
		return
	}
	methods, err := h.svc.ListPaymentMethods(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]map[string]any, len(methods))
	for i, m := range methods {
		out[i] = methodToJSON(m)
	}
	writeJSON(w, http.StatusOK, out)
}

// SetDefault handles PUT /v1/me/payment-methods/{id}/default (US-062).
func (h *Handler) SetDefault(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "missing X-User-ID")
		return
	}
	methodID := r.PathValue("id")
	if err := h.svc.SetDefaultMethod(r.Context(), userID, methodID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// RemoveMethod handles DELETE /v1/me/payment-methods/{id} (US-062).
func (h *Handler) RemoveMethod(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "missing X-User-ID")
		return
	}
	methodID := r.PathValue("id")
	if err := h.svc.RemoveMethod(r.Context(), userID, methodID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GetLedger handles GET /v1/trips/{id}/ledger.
func (h *Handler) GetLedger(w http.ResponseWriter, r *http.Request) {
	tripID := r.PathValue("id")
	entries, err := h.svc.GetLedger(r.Context(), tripID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]map[string]any, len(entries))
	for i, e := range entries {
		out[i] = map[string]any{
			"id":           e.ID,
			"trip_id":      e.TripID,
			"type":         e.Type,
			"amount_minor": e.AmountMinor,
			"currency":     e.Currency,
			"reference":    e.Reference,
			"created_at":   e.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": out})
}

func methodToJSON(m *domain.PaymentMethod) map[string]any {
	return map[string]any{
		"id":         m.ID,
		"brand":      m.Brand,
		"last4":      m.Last4,
		"is_default": m.IsDefault,
		"created_at": m.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return false
	}
	return true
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
