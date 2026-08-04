package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	ratinghttp "rideflow.io/rating/internal/adapters/http"
	"rideflow.io/rating/internal/domain"
)

type fakeSvc struct {
	rating *domain.Rating
	rep    *domain.Reputation
	err    error
}

func (f *fakeSvc) SubmitRating(_ context.Context, _, _, _ string, _ int, _ string) (*domain.Rating, error) {
	return f.rating, f.err
}

func (f *fakeSvc) GetReputation(_ context.Context, _ string) (*domain.Reputation, error) {
	return f.rep, f.err
}

func TestSubmitRating_ok(t *testing.T) {
	svc := &fakeSvc{rating: &domain.Rating{ID: "r1", TripID: "t1", RaterID: "u1", RateeID: "d1", Score: 5}}
	h := ratinghttp.NewHandler(svc)
	body, _ := json.Marshal(map[string]any{"ratee_id": "d1", "score": 5, "comment": "great"})
	req := httptest.NewRequest(http.MethodPost, "/v1/trips/t1/ratings", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-User-ID", "u1")
	req.SetPathValue("id", "t1")
	rr := httptest.NewRecorder()
	http.HandlerFunc(h.SubmitRating).ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body: %s", rr.Code, rr.Body)
	}
}

func TestSubmitRating_window_closed(t *testing.T) {
	svc := &fakeSvc{err: domain.ErrWindowClosed}
	h := ratinghttp.NewHandler(svc)
	body, _ := json.Marshal(map[string]any{"ratee_id": "d1", "score": 4})
	req := httptest.NewRequest(http.MethodPost, "/v1/trips/t1/ratings", bytes.NewReader(body))
	req.Header.Set("X-User-ID", "u1")
	req.SetPathValue("id", "t1")
	rr := httptest.NewRecorder()
	http.HandlerFunc(h.SubmitRating).ServeHTTP(rr, req)
	if rr.Code != http.StatusGone {
		t.Fatalf("status = %d, want 410", rr.Code)
	}
}

func TestGetReputation_ok(t *testing.T) {
	svc := &fakeSvc{rep: &domain.Reputation{UserID: "d1", AverageScore: 4.5, Count: 10}}
	h := ratinghttp.NewHandler(svc)
	req := httptest.NewRequest(http.MethodGet, "/v1/users/d1/reputation", nil)
	req.SetPathValue("id", "d1")
	rr := httptest.NewRecorder()
	http.HandlerFunc(h.GetReputation).ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	var resp map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &resp)
	if resp["average_score"].(float64) != 4.5 {
		t.Fatalf("average_score = %v, want 4.5", resp["average_score"])
	}
}
