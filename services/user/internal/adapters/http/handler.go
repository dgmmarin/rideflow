// Package http wires chi routes to the UserService use-cases.
package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"rideflow.io/user/internal/app"
	"rideflow.io/user/internal/domain"
)

// UserSvc is the subset the handler needs.
type UserSvc interface {
	GetProfile(ctx context.Context, userID string) (*domain.Profile, error)
	UpdateProfile(ctx context.Context, userID, displayName string) (*domain.Profile, error)
	RegisterAsDriver(ctx context.Context, userID string) (*domain.DriverProfile, error)
	GetDriverPublicProfile(ctx context.Context, driverID string) (*app.DriverPublicProfile, error)
	AddVehicle(ctx context.Context, driverID, plate string, pt domain.ProductType) (*domain.Vehicle, error)
	UpdateVehicle(ctx context.Context, driverID, vehicleID, plate string, pt domain.ProductType) (*domain.Vehicle, error)
	UploadDocument(ctx context.Context, driverID, docType, fileURL string, expiresAt *time.Time) (*domain.Document, error)
	ReviewDocument(ctx context.Context, docID, reviewerID string, approve bool) (*domain.Document, error)
}

// HealthChecker knows whether all dependencies are up.
type HealthChecker interface {
	Ready(ctx context.Context) error
}

// Handler holds all dependencies.
type Handler struct {
	svc    UserSvc
	health HealthChecker
}

func NewHandler(svc UserSvc, health HealthChecker) *Handler {
	return &Handler{svc: svc, health: health}
}

// Healthz — liveness.
func (h *Handler) Healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Readyz — readiness.
func (h *Handler) Readyz(w http.ResponseWriter, r *http.Request) {
	if err := h.health.Ready(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "not ready", "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// GetMyProfile handles GET /v1/me
func (h *Handler) GetMyProfile(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "missing X-User-ID")
		return
	}
	p, err := h.svc.GetProfile(r.Context(), userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "profile not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, profileToJSON(p))
}

// UpdateMyProfile handles PATCH /v1/me
func (h *Handler) UpdateMyProfile(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "missing X-User-ID")
		return
	}
	var req struct {
		DisplayName string `json:"display_name"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	p, err := h.svc.UpdateProfile(r.Context(), userID, req.DisplayName)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, profileToJSON(p))
}

// RegisterAsDriver handles POST /v1/me/driver
func (h *Handler) RegisterAsDriver(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "missing X-User-ID")
		return
	}
	dp, err := h.svc.RegisterAsDriver(r.Context(), userID)
	if err != nil {
		if errors.Is(err, domain.ErrDriverProfileExists) {
			writeError(w, http.StatusConflict, "driver profile already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, driverProfileToJSON(dp))
}

// GetDriverPublicProfile handles GET /v1/drivers/{id}
func (h *Handler) GetDriverPublicProfile(w http.ResponseWriter, r *http.Request) {
	driverID := r.PathValue("id")
	pub, err := h.svc.GetDriverPublicProfile(r.Context(), driverID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "driver not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	resp := map[string]any{
		"id":           pub.Profile.ID,
		"display_name": pub.Profile.DisplayName,
		"status":       string(pub.Driver.Status),
		"rating_avg":   pub.Driver.RatingAvg,
	}
	if pub.Vehicle != nil {
		resp["vehicle"] = vehicleToJSON(pub.Vehicle)
	}
	writeJSON(w, http.StatusOK, resp)
}

// AddVehicle handles POST /v1/vehicles
func (h *Handler) AddVehicle(w http.ResponseWriter, r *http.Request) {
	driverID := r.Header.Get("X-User-ID")
	if driverID == "" {
		writeError(w, http.StatusUnauthorized, "missing X-User-ID")
		return
	}
	var req struct {
		Plate       string `json:"plate"`
		ProductType string `json:"product_type"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	v, err := h.svc.AddVehicle(r.Context(), driverID, req.Plate, domain.ProductType(req.ProductType))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, vehicleToJSON(v))
}

// UpdateVehicle handles PUT /v1/vehicles/{id}
func (h *Handler) UpdateVehicle(w http.ResponseWriter, r *http.Request) {
	driverID := r.Header.Get("X-User-ID")
	vehicleID := r.PathValue("id")
	var req struct {
		Plate       string `json:"plate"`
		ProductType string `json:"product_type"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	v, err := h.svc.UpdateVehicle(r.Context(), driverID, vehicleID, req.Plate, domain.ProductType(req.ProductType))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "vehicle not found")
			return
		}
		if errors.Is(err, domain.ErrForbidden) {
			writeError(w, http.StatusForbidden, "vehicle belongs to another driver")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, vehicleToJSON(v))
}

// UploadDocument handles POST /v1/me/documents (US-039).
func (h *Handler) UploadDocument(w http.ResponseWriter, r *http.Request) {
	driverID := r.Header.Get("X-User-ID")
	if driverID == "" {
		writeError(w, http.StatusUnauthorized, "missing X-User-ID")
		return
	}
	var req struct {
		Type      string  `json:"type"`
		FileURL   string  `json:"file_url"`
		ExpiresAt *string `json:"expires_at"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Type == "" || req.FileURL == "" {
		writeError(w, http.StatusBadRequest, "type and file_url are required")
		return
	}
	var expiresAt *time.Time
	if req.ExpiresAt != nil {
		t, err := time.Parse("2006-01-02", *req.ExpiresAt)
		if err == nil {
			expiresAt = &t
		}
	}
	doc, err := h.svc.UploadDocument(r.Context(), driverID, req.Type, req.FileURL, expiresAt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, docToJSON(doc))
}

// ReviewDocument handles POST /v1/admin/documents/{id}/review (US-040).
func (h *Handler) ReviewDocument(w http.ResponseWriter, r *http.Request) {
	reviewerID := r.Header.Get("X-User-ID")
	if reviewerID == "" {
		writeError(w, http.StatusUnauthorized, "missing X-User-ID")
		return
	}
	docID := r.PathValue("id")
	var req struct {
		Approve bool `json:"approve"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	doc, err := h.svc.ReviewDocument(r.Context(), docID, reviewerID, req.Approve)
	if err != nil {
		if errors.Is(err, domain.ErrDocumentNotFound) {
			writeError(w, http.StatusNotFound, "document not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, docToJSON(doc))
}

// ---- helpers ---------------------------------------------------------------

func profileToJSON(p *domain.Profile) map[string]any {
	return map[string]any{
		"id":           p.ID,
		"display_name": p.DisplayName,
		"phone":        p.Phone,
		"role":         string(p.Role),
		"created_at":   p.CreatedAt,
	}
}

func driverProfileToJSON(dp *domain.DriverProfile) map[string]any {
	return map[string]any{
		"profile_id": dp.ProfileID,
		"status":     string(dp.Status),
		"rating_avg": dp.RatingAvg,
	}
}

func vehicleToJSON(v *domain.Vehicle) map[string]any {
	return map[string]any{
		"id":           v.ID,
		"driver_id":    v.DriverID,
		"plate":        v.Plate,
		"product_type": string(v.ProductType),
	}
}

func docToJSON(d *domain.Document) map[string]any {
	out := map[string]any{
		"id":         d.ID,
		"driver_id":  d.DriverID,
		"type":       d.Type,
		"file_url":   d.FileURL,
		"status":     string(d.Status),
		"created_at": d.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
	if d.ExpiresAt != nil {
		out["expires_at"] = d.ExpiresAt.Format("2006-01-02")
	}
	return out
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
