// Package http provides HTTP handlers for the rating service.
package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"rideflow.io/rating/internal/domain"
)

// RatingSvc is the subset of app.RatingService the handler needs.
type RatingSvc interface {
	SubmitRating(ctx context.Context, tripID, raterID, rateeID string, score int, comment string) (*domain.Rating, error)
	GetReputation(ctx context.Context, userID string) (*domain.Reputation, error)
}

// Handler holds HTTP-layer dependencies.
type Handler struct{ svc RatingSvc }

func NewHandler(svc RatingSvc) *Handler { return &Handler{svc: svc} }

func (h *Handler) Healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// SubmitRating handles POST /v1/trips/{id}/ratings (US-073).
func (h *Handler) SubmitRating(w http.ResponseWriter, r *http.Request) {
	tripID := r.PathValue("id")
	raterID := r.Header.Get("X-User-ID")
	if raterID == "" {
		writeError(w, http.StatusUnauthorized, "missing X-User-ID")
		return
	}
	var req struct {
		RateeID string `json:"ratee_id"`
		Score   int    `json:"score"`
		Comment string `json:"comment"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.RateeID == "" || req.Score == 0 {
		writeError(w, http.StatusBadRequest, "ratee_id and score are required")
		return
	}
	rating, err := h.svc.SubmitRating(r.Context(), tripID, raterID, req.RateeID, req.Score, req.Comment)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrWindowClosed):
			writeError(w, http.StatusGone, err.Error())
		case errors.Is(err, domain.ErrAlreadyRated):
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, domain.ErrInvalidScore):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":         rating.ID,
		"trip_id":    rating.TripID,
		"rater_id":   rating.RaterID,
		"ratee_id":   rating.RateeID,
		"score":      rating.Score,
		"comment":    rating.Comment,
		"created_at": rating.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	})
}

// GetReputation handles GET /v1/users/{id}/reputation (US-075).
func (h *Handler) GetReputation(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")
	rep, err := h.svc.GetReputation(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":       rep.UserID,
		"average_score": rep.AverageScore,
		"count":         rep.Count,
	})
}

// InternalGetReputation handles GET /v1/internal/users/{id}/reputation (US-076 — for matching service).
func (h *Handler) InternalGetReputation(w http.ResponseWriter, r *http.Request) {
	h.GetReputation(w, r)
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
