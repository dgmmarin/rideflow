// Package http wires chi routes to the LocationService use-cases.
package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"rideflow.io/location/internal/domain"
	"rideflow.io/location/internal/ports"
)

// LocationSvc is the subset of app.LocationService the handler needs.
type LocationSvc interface {
	GoOnline(ctx context.Context, driverID string, pt domain.ProductType, lat, lon float64) error
	Ping(ctx context.Context, driverID string, lat, lon float64) error
	GoOffline(ctx context.Context, driverID string) error
	NearbyDrivers(ctx context.Context, lat, lon float64, radiusKm float64, pt domain.ProductType) ([]ports.NearbyCandidate, error)
}

// HealthChecker knows whether the service is ready to serve traffic.
type HealthChecker interface {
	Ready(ctx context.Context) error
}

// Handler holds all HTTP-layer dependencies.
type Handler struct {
	svc    LocationSvc
	health HealthChecker
}

func NewHandler(svc LocationSvc, health HealthChecker) *Handler {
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

// GoOnline handles POST /v1/drivers/me/online (US-023).
func (h *Handler) GoOnline(w http.ResponseWriter, r *http.Request) {
	driverID := r.Header.Get("X-User-ID")
	if driverID == "" {
		writeError(w, http.StatusUnauthorized, "missing X-User-ID")
		return
	}
	var req struct {
		ProductType string  `json:"product_type"`
		Lat         float64 `json:"lat"`
		Lon         float64 `json:"lon"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.ProductType == "" {
		writeError(w, http.StatusBadRequest, "product_type is required")
		return
	}
	if err := h.svc.GoOnline(r.Context(), driverID, domain.ProductType(req.ProductType), req.Lat, req.Lon); err != nil {
		if errors.Is(err, domain.ErrInvalidPosition) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "online"})
}

// Ping handles POST /v1/drivers/me/location (US-024, US-026).
func (h *Handler) Ping(w http.ResponseWriter, r *http.Request) {
	driverID := r.Header.Get("X-User-ID")
	if driverID == "" {
		writeError(w, http.StatusUnauthorized, "missing X-User-ID")
		return
	}
	var req struct {
		Lat float64 `json:"lat"`
		Lon float64 `json:"lon"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.svc.Ping(r.Context(), driverID, req.Lat, req.Lon); err != nil {
		if errors.Is(err, domain.ErrInvalidPosition) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GoOffline handles DELETE /v1/drivers/me/online (US-025).
func (h *Handler) GoOffline(w http.ResponseWriter, r *http.Request) {
	driverID := r.Header.Get("X-User-ID")
	if driverID == "" {
		writeError(w, http.StatusUnauthorized, "missing X-User-ID")
		return
	}
	if err := h.svc.GoOffline(r.Context(), driverID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// NearbyDrivers handles GET /v1/drivers/nearby (US-027, US-028, US-029).
// Query params: lat, lon (required), radius (km, default 5), product_type (default X).
func (h *Handler) NearbyDrivers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	lat, err1 := strconv.ParseFloat(q.Get("lat"), 64)
	lon, err2 := strconv.ParseFloat(q.Get("lon"), 64)
	if err1 != nil || err2 != nil {
		writeError(w, http.StatusBadRequest, "lat and lon are required numeric query params")
		return
	}

	radius := 5.0
	if s := q.Get("radius"); s != "" {
		if v, err := strconv.ParseFloat(s, 64); err == nil && v > 0 {
			radius = v
		}
	}

	pt := domain.ProductType(q.Get("product_type"))
	if pt == "" {
		pt = domain.ProductTypeX
	}

	candidates, err := h.svc.NearbyDrivers(r.Context(), lat, lon, radius, pt)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidPosition) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	type driverItem struct {
		DriverID   string  `json:"driver_id"`
		Lat        float64 `json:"lat"`
		Lon        float64 `json:"lon"`
		DistanceKm float64 `json:"distance_km"`
	}
	items := make([]driverItem, len(candidates))
	for i, c := range candidates {
		items[i] = driverItem{
			DriverID:   c.DriverID,
			Lat:        c.Lat,
			Lon:        c.Lon,
			DistanceKm: c.DistanceKm,
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"drivers": items})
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
