package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	triphttp "rideflow.io/trip/internal/adapters/http"
	"rideflow.io/trip/internal/domain"
)

type fakeSvc struct {
	trip *domain.Trip
	err  error
}

func (f *fakeSvc) CreateTrip(_ context.Context, _, _ string, _, _ domain.Location) (*domain.Trip, error) {
	return f.trip, f.err
}

func (f *fakeSvc) GetTrip(_ context.Context, _, _ string) (*domain.Trip, error) {
	return f.trip, f.err
}

func (f *fakeSvc) Advance(_ context.Context, _, _ string, _ domain.TripState, _ string, _ map[string]any) (*domain.Trip, error) {
	return f.trip, f.err
}

func (f *fakeSvc) StartMatching(_ context.Context, _ string) (*domain.Trip, error) {
	return f.trip, f.err
}

func (f *fakeSvc) MatchTrip(_ context.Context, _, _ string) (*domain.Trip, error) {
	return f.trip, f.err
}

func (f *fakeSvc) NoDriversFound(_ context.Context, _ string) (*domain.Trip, error) {
	return f.trip, f.err
}

func (f *fakeSvc) CompleteTrip(_ context.Context, _, _ string) (*domain.Trip, error) {
	return f.trip, f.err
}

func (f *fakeSvc) CancelTrip(_ context.Context, _, _ string) (*domain.Trip, error) {
	return f.trip, f.err
}

func (f *fakeSvc) GetTripEvents(_ context.Context, _, _ string) ([]*domain.TripEvent, error) {
	return nil, f.err
}

type fakeHealth struct{}

func (f *fakeHealth) Ready(_ context.Context) error { return nil }

func goodTrip() *domain.Trip {
	return &domain.Trip{
		ID:          "trip-001",
		RiderID:     "rider-1",
		State:       domain.TripStateRequested,
		ProductType: "economy",
		QuotedFare:  domain.Money{AmountMinor: 570, Currency: "USD"},
	}
}

func postWithHeader(handler http.Handler, path string, body any, userID string) *httptest.ResponseRecorder {
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if userID != "" {
		req.Header.Set("X-User-ID", userID)
	}
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	return rr
}

func TestCreateTrip_ok(t *testing.T) {
	h := triphttp.NewHandler(&fakeSvc{trip: goodTrip()}, &fakeHealth{})
	rr := postWithHeader(http.HandlerFunc(h.CreateTrip), "/v1/trips", map[string]any{
		"quote_id": "q001",
		"pickup":   map[string]float64{"lat": 40.71, "lng": -74.00},
		"dropoff":  map[string]float64{"lat": 40.73, "lng": -73.99},
	}, "rider-1")
	if rr.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body: %s", rr.Code, rr.Body)
	}
	var resp map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &resp)
	if resp["state"] != "REQUESTED" {
		t.Fatalf("state = %v, want REQUESTED", resp["state"])
	}
}

func TestCreateTrip_no_user_id(t *testing.T) {
	h := triphttp.NewHandler(&fakeSvc{}, &fakeHealth{})
	rr := postWithHeader(http.HandlerFunc(h.CreateTrip), "/v1/trips", map[string]any{
		"quote_id": "q001",
	}, "")
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rr.Code)
	}
}

func TestCreateTrip_missing_quote_id(t *testing.T) {
	h := triphttp.NewHandler(&fakeSvc{}, &fakeHealth{})
	rr := postWithHeader(http.HandlerFunc(h.CreateTrip), "/v1/trips", map[string]any{}, "rider-1")
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rr.Code)
	}
}

func TestCreateTrip_quote_invalid_returns_409(t *testing.T) {
	h := triphttp.NewHandler(&fakeSvc{err: domain.ErrQuoteInvalid}, &fakeHealth{})
	rr := postWithHeader(http.HandlerFunc(h.CreateTrip), "/v1/trips", map[string]any{
		"quote_id": "expired",
	}, "rider-1")
	if rr.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", rr.Code)
	}
}

func TestGetTrip_forbidden(t *testing.T) {
	h := triphttp.NewHandler(&fakeSvc{err: domain.ErrForbidden}, &fakeHealth{})
	req := httptest.NewRequest(http.MethodGet, "/v1/trips/t1", nil)
	req.Header.Set("X-User-ID", "stranger")
	req.SetPathValue("id", "t1")
	rr := httptest.NewRecorder()
	http.HandlerFunc(h.GetTrip).ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rr.Code)
	}
}

func TestAdvance_illegal_transition_returns_409(t *testing.T) {
	h := triphttp.NewHandler(&fakeSvc{err: domain.ErrIllegalTransition}, &fakeHealth{})
	req := httptest.NewRequest(http.MethodPost, "/v1/trips/t1/arrive", nil)
	req.Header.Set("X-User-ID", "driver-1")
	req.SetPathValue("id", "t1")
	rr := httptest.NewRecorder()
	http.HandlerFunc(h.Arrive).ServeHTTP(rr, req)
	if rr.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", rr.Code)
	}
}

func TestAdvance_not_found(t *testing.T) {
	h := triphttp.NewHandler(&fakeSvc{err: errors.Join(domain.ErrTripNotFound, errors.New("x"))}, &fakeHealth{})
	req := httptest.NewRequest(http.MethodPost, "/v1/trips/ghost/arrive", nil)
	req.Header.Set("X-User-ID", "driver-1")
	req.SetPathValue("id", "ghost")
	rr := httptest.NewRecorder()
	http.HandlerFunc(h.Arrive).ServeHTTP(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rr.Code)
	}
}
