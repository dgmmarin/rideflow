// Package http wires chi routes to the TripService use-cases.
package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"rideflow.io/trip/internal/domain"
)

// TripSvc is the subset of app.TripService the handler needs.
type TripSvc interface {
	CreateTrip(ctx context.Context, riderID, quoteID string, pickup, dropoff domain.Location) (*domain.Trip, error)
	GetTrip(ctx context.Context, tripID, callerID string) (*domain.Trip, error)
	Advance(ctx context.Context, tripID, actorID string, to domain.TripState, eventType string, extra map[string]any) (*domain.Trip, error)
	StartMatching(ctx context.Context, tripID string) (*domain.Trip, error)
	MatchTrip(ctx context.Context, tripID, driverID string) (*domain.Trip, error)
	NoDriversFound(ctx context.Context, tripID string) (*domain.Trip, error)
	CompleteTrip(ctx context.Context, tripID, actorID string) (*domain.Trip, error)
	CancelTrip(ctx context.Context, tripID, actorID string) (*domain.Trip, error)
	GetTripEvents(ctx context.Context, tripID, callerID string) ([]*domain.TripEvent, error)
}

// HealthChecker reports service readiness.
type HealthChecker interface {
	Ready(ctx context.Context) error
}

// Handler holds all HTTP-layer dependencies.
type Handler struct {
	svc    TripSvc
	health HealthChecker
}

func NewHandler(svc TripSvc, health HealthChecker) *Handler {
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

// CreateTrip handles POST /v1/trips (US-018).
func (h *Handler) CreateTrip(w http.ResponseWriter, r *http.Request) {
	riderID := r.Header.Get("X-User-ID")
	if riderID == "" {
		writeError(w, http.StatusUnauthorized, "missing X-User-ID")
		return
	}
	var req struct {
		QuoteID string `json:"quote_id"`
		Pickup  struct {
			Lat float64 `json:"lat"`
			Lng float64 `json:"lng"`
		} `json:"pickup"`
		Dropoff struct {
			Lat float64 `json:"lat"`
			Lng float64 `json:"lng"`
		} `json:"dropoff"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.QuoteID == "" {
		writeError(w, http.StatusBadRequest, "quote_id is required")
		return
	}

	trip, err := h.svc.CreateTrip(r.Context(), riderID, req.QuoteID,
		domain.Location{Lat: req.Pickup.Lat, Lng: req.Pickup.Lng},
		domain.Location{Lat: req.Dropoff.Lat, Lng: req.Dropoff.Lng},
	)
	if err != nil {
		if errors.Is(err, domain.ErrQuoteInvalid) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, tripToJSON(trip))
}

// GetTrip handles GET /v1/trips/{id}.
func (h *Handler) GetTrip(w http.ResponseWriter, r *http.Request) {
	callerID := r.Header.Get("X-User-ID")
	tripID := r.PathValue("id")
	trip, err := h.svc.GetTrip(r.Context(), tripID, callerID)
	if err != nil {
		if errors.Is(err, domain.ErrTripNotFound) {
			writeError(w, http.StatusNotFound, "trip not found")
			return
		}
		if errors.Is(err, domain.ErrForbidden) {
			writeError(w, http.StatusForbidden, "not a participant")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, tripToJSON(trip))
}

// Arrive handles POST /v1/trips/{id}/arrive — MATCHED → ARRIVING (US-034).
func (h *Handler) Arrive(w http.ResponseWriter, r *http.Request) {
	h.advanceHandler(w, r, domain.TripStateArriving, "TripArriving")
}

// Start handles POST /v1/trips/{id}/start — ARRIVING → IN_PROGRESS (US-035).
func (h *Handler) Start(w http.ResponseWriter, r *http.Request) {
	h.advanceHandler(w, r, domain.TripStateInProgress, "TripInProgress")
}

// Complete handles POST /v1/trips/{id}/complete — IN_PROGRESS → COMPLETED (US-036).
func (h *Handler) Complete(w http.ResponseWriter, r *http.Request) {
	actorID := r.Header.Get("X-User-ID")
	if actorID == "" {
		writeError(w, http.StatusUnauthorized, "missing X-User-ID")
		return
	}
	tripID := r.PathValue("id")
	trip, err := h.svc.CompleteTrip(r.Context(), tripID, actorID)
	if err != nil {
		if errors.Is(err, domain.ErrTripNotFound) {
			writeError(w, http.StatusNotFound, "trip not found")
			return
		}
		if errors.Is(err, domain.ErrForbidden) {
			writeError(w, http.StatusForbidden, "not a participant")
			return
		}
		if errors.Is(err, domain.ErrIllegalTransition) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, tripToJSON(trip))
}

// Cancel handles POST /v1/trips/{id}/cancel (US-043–046).
func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request) {
	actorID := r.Header.Get("X-User-ID")
	if actorID == "" {
		writeError(w, http.StatusUnauthorized, "missing X-User-ID")
		return
	}
	tripID := r.PathValue("id")
	trip, err := h.svc.CancelTrip(r.Context(), tripID, actorID)
	if err != nil {
		if errors.Is(err, domain.ErrTripNotFound) {
			writeError(w, http.StatusNotFound, "trip not found")
			return
		}
		if errors.Is(err, domain.ErrForbidden) {
			writeError(w, http.StatusForbidden, "not a participant")
			return
		}
		if errors.Is(err, domain.ErrIllegalTransition) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, tripToJSON(trip))
}

// Events handles GET /v1/trips/{id}/events — returns ordered event log (US-038).
func (h *Handler) Events(w http.ResponseWriter, r *http.Request) {
	callerID := r.Header.Get("X-User-ID")
	tripID := r.PathValue("id")
	events, err := h.svc.GetTripEvents(r.Context(), tripID, callerID)
	if err != nil {
		if errors.Is(err, domain.ErrTripNotFound) {
			writeError(w, http.StatusNotFound, "trip not found")
			return
		}
		if errors.Is(err, domain.ErrForbidden) {
			writeError(w, http.StatusForbidden, "not a participant")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	type evJSON struct {
		ID      string          `json:"id"`
		TripID  string          `json:"trip_id"`
		Type    string          `json:"type"`
		Payload json.RawMessage `json:"payload"`
		At      string          `json:"at"`
	}
	out := make([]evJSON, len(events))
	for i, e := range events {
		out[i] = evJSON{
			ID:      e.ID,
			TripID:  e.TripID,
			Type:    e.Type,
			Payload: json.RawMessage(e.Payload),
			At:      e.At.Format("2006-01-02T15:04:05Z07:00"),
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": out})
}

// Matching handles POST /v1/internal/trips/{id}/matching — REQUESTED → MATCHING (system).
func (h *Handler) Matching(w http.ResponseWriter, r *http.Request) {
	tripID := r.PathValue("id")
	trip, err := h.svc.StartMatching(r.Context(), tripID)
	if err != nil {
		writeSystemError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tripToJSON(trip))
}

// Match handles POST /v1/internal/trips/{id}/match — MATCHING → MATCHED (system).
func (h *Handler) Match(w http.ResponseWriter, r *http.Request) {
	tripID := r.PathValue("id")
	var req struct {
		DriverID string `json:"driver_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.DriverID == "" {
		writeError(w, http.StatusBadRequest, "driver_id is required")
		return
	}
	trip, err := h.svc.MatchTrip(r.Context(), tripID, req.DriverID)
	if err != nil {
		writeSystemError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tripToJSON(trip))
}

// NoDrivers handles POST /v1/internal/trips/{id}/no-drivers — MATCHING → NO_DRIVERS (system).
func (h *Handler) NoDrivers(w http.ResponseWriter, r *http.Request) {
	tripID := r.PathValue("id")
	trip, err := h.svc.NoDriversFound(r.Context(), tripID)
	if err != nil {
		writeSystemError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tripToJSON(trip))
}

func (h *Handler) advanceHandler(w http.ResponseWriter, r *http.Request, to domain.TripState, eventType string) {
	actorID := r.Header.Get("X-User-ID")
	if actorID == "" {
		writeError(w, http.StatusUnauthorized, "missing X-User-ID")
		return
	}
	tripID := r.PathValue("id")
	trip, err := h.svc.Advance(r.Context(), tripID, actorID, to, eventType, nil)
	if err != nil {
		if errors.Is(err, domain.ErrTripNotFound) {
			writeError(w, http.StatusNotFound, "trip not found")
			return
		}
		if errors.Is(err, domain.ErrForbidden) {
			writeError(w, http.StatusForbidden, "not a participant")
			return
		}
		if errors.Is(err, domain.ErrIllegalTransition) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, tripToJSON(trip))
}

// ---- helpers ---------------------------------------------------------------

func tripToJSON(t *domain.Trip) map[string]any {
	m := map[string]any{
		"id":           t.ID,
		"state":        string(t.State),
		"rider_id":     t.RiderID,
		"pickup":       map[string]float64{"lat": t.Pickup.Lat, "lng": t.Pickup.Lng},
		"dropoff":      map[string]float64{"lat": t.Dropoff.Lat, "lng": t.Dropoff.Lng},
		"product_type": t.ProductType,
		"quoted_fare": map[string]any{
			"amount_minor": t.QuotedFare.AmountMinor,
			"currency":     t.QuotedFare.Currency,
		},
		"requested_at": t.RequestedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
	if t.DriverID != "" {
		m["driver_id"] = t.DriverID
	}
	if t.FinalFare.AmountMinor > 0 {
		m["final_fare"] = map[string]any{
			"amount_minor": t.FinalFare.AmountMinor,
			"currency":     t.FinalFare.Currency,
		}
	}
	return m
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

func writeSystemError(w http.ResponseWriter, err error) {
	if errors.Is(err, domain.ErrTripNotFound) {
		writeError(w, http.StatusNotFound, "trip not found")
		return
	}
	if errors.Is(err, domain.ErrIllegalTransition) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeError(w, http.StatusInternalServerError, err.Error())
}
