// Package http wires chi routes to the PricingService use-cases.
package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"rideflow.io/pricing/internal/domain"
)

// PricingSvc is the subset of app.PricingService the handler needs.
type PricingSvc interface {
	CreateQuote(ctx context.Context, fromLat, fromLng, toLat, toLng float64, productType string) (*domain.Quote, error)
	GetQuote(ctx context.Context, id string) (*domain.Quote, error)
	ComputeFinalFare(ctx context.Context, quoteID string, actualDistanceM, actualDurationS int64) (domain.Money, error)
}

// HealthChecker reports service readiness.
type HealthChecker interface {
	Ready(ctx context.Context) error
}

// Handler holds all HTTP-layer dependencies.
type Handler struct {
	svc    PricingSvc
	health HealthChecker
}

func NewHandler(svc PricingSvc, health HealthChecker) *Handler {
	return &Handler{svc: svc, health: health}
}

func (h *Handler) Healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) Readyz(w http.ResponseWriter, r *http.Request) {
	if err := h.health.Ready(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "not ready", "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// CreateQuote handles POST /v1/quotes (US-017).
func (h *Handler) CreateQuote(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Pickup struct {
			Lat float64 `json:"lat"`
			Lng float64 `json:"lng"`
		} `json:"pickup"`
		Dropoff struct {
			Lat float64 `json:"lat"`
			Lng float64 `json:"lng"`
		} `json:"dropoff"`
		ProductType string `json:"product_type"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.ProductType == "" {
		writeError(w, http.StatusBadRequest, "product_type is required")
		return
	}

	q, err := h.svc.CreateQuote(r.Context(),
		req.Pickup.Lat, req.Pickup.Lng,
		req.Dropoff.Lat, req.Dropoff.Lng,
		req.ProductType,
	)
	if err != nil {
		if errors.Is(err, domain.ErrUnknownProduct) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, quoteToJSON(q))
}

// GetQuote handles GET /v1/quotes/{id} (internal, used by trip service for US-018).
func (h *Handler) GetQuote(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	q, err := h.svc.GetQuote(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrQuoteNotFound) {
			writeError(w, http.StatusNotFound, "quote not found")
			return
		}
		if errors.Is(err, domain.ErrQuoteExpired) {
			writeError(w, http.StatusGone, "quote expired")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, quoteToJSON(q))
}

// FinalFare handles POST /v1/internal/quotes/{id}/final-fare (US-057–059).
// Called by the trip service on trip completion to get the actual charged amount.
func (h *Handler) FinalFare(w http.ResponseWriter, r *http.Request) {
	quoteID := r.PathValue("id")
	var req struct {
		DistanceM int64 `json:"distance_m"`
		DurationS int64 `json:"duration_s"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	fare, err := h.svc.ComputeFinalFare(r.Context(), quoteID, req.DistanceM, req.DurationS)
	if err != nil {
		if errors.Is(err, domain.ErrQuoteNotFound) {
			writeError(w, http.StatusNotFound, "quote not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"amount_minor": fare.AmountMinor,
		"currency":     fare.Currency,
	})
}

// ---- helpers ---------------------------------------------------------------

func quoteToJSON(q *domain.Quote) map[string]any {
	return map[string]any{
		"id":               q.ID,
		"product_type":     q.ProductType,
		"distance_m":       q.DistanceM,
		"duration_s":       q.DurationS,
		"fare":             map[string]any{"amount_minor": q.Fare.AmountMinor, "currency": q.Fare.Currency},
		"surge_multiplier": q.SurgeMultiplier,
		"expires_at":       q.ExpiresAt.Format("2006-01-02T15:04:05Z07:00"),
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
