package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	pricinghttp "rideflow.io/pricing/internal/adapters/http"
	"rideflow.io/pricing/internal/domain"
)

// fakeSvc implements the PricingSvc interface.
type fakeSvc struct {
	quote *domain.Quote
	err   error
}

func (f *fakeSvc) CreateQuote(_ context.Context, _, _, _, _ float64, _ string) (*domain.Quote, error) {
	return f.quote, f.err
}

func (f *fakeSvc) GetQuote(_ context.Context, _ string) (*domain.Quote, error) {
	return f.quote, f.err
}

func (f *fakeSvc) ComputeFinalFare(_ context.Context, _ string, _, _ int64) (domain.Money, error) {
	if f.quote != nil {
		return f.quote.Fare, f.err
	}
	return domain.Money{}, f.err
}

type fakeHealth struct{ err error }

func (f *fakeHealth) Ready(_ context.Context) error { return f.err }

func goodQuote() *domain.Quote {
	return &domain.Quote{
		ID:              "q001",
		ProductType:     "economy",
		DistanceM:       5000,
		DurationS:       720,
		Fare:            domain.Money{AmountMinor: 570, Currency: "USD"},
		SurgeMultiplier: 1.0,
		ExpiresAt:       time.Now().UTC().Add(5 * time.Minute),
	}
}

func post(handler http.Handler, body any) *httptest.ResponseRecorder {
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/v1/quotes", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	return rr
}

func TestCreateQuote_ok(t *testing.T) {
	h := pricinghttp.NewHandler(&fakeSvc{quote: goodQuote()}, &fakeHealth{})
	rr := post(http.HandlerFunc(h.CreateQuote), map[string]any{
		"pickup":       map[string]float64{"lat": 40.71, "lng": -74.00},
		"dropoff":      map[string]float64{"lat": 40.73, "lng": -73.99},
		"product_type": "economy",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rr.Code, rr.Body)
	}
	var resp map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &resp)
	if resp["id"] != "q001" {
		t.Fatalf("id = %v, want q001", resp["id"])
	}
	fare := resp["fare"].(map[string]any)
	if fare["amount_minor"].(float64) != 570 {
		t.Fatalf("amount_minor = %v, want 570", fare["amount_minor"])
	}
}

func TestCreateQuote_missing_product_type(t *testing.T) {
	h := pricinghttp.NewHandler(&fakeSvc{}, &fakeHealth{})
	rr := post(http.HandlerFunc(h.CreateQuote), map[string]any{
		"pickup":  map[string]float64{"lat": 40.71, "lng": -74.00},
		"dropoff": map[string]float64{"lat": 40.73, "lng": -73.99},
	})
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rr.Code)
	}
}

func TestCreateQuote_unknown_product(t *testing.T) {
	h := pricinghttp.NewHandler(&fakeSvc{err: domain.ErrUnknownProduct}, &fakeHealth{})
	rr := post(http.HandlerFunc(h.CreateQuote), map[string]any{
		"pickup":       map[string]float64{"lat": 40.71, "lng": -74.00},
		"dropoff":      map[string]float64{"lat": 40.73, "lng": -73.99},
		"product_type": "spaceship",
	})
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rr.Code)
	}
}

func TestGetQuote_expired(t *testing.T) {
	h := pricinghttp.NewHandler(&fakeSvc{err: domain.ErrQuoteExpired}, &fakeHealth{})
	req := httptest.NewRequest(http.MethodGet, "/v1/quotes/q001", nil)
	rr := httptest.NewRecorder()
	// Manually wire PathValue for Go 1.22+ stdlib routing.
	req.SetPathValue("id", "q001")
	http.HandlerFunc(h.GetQuote).ServeHTTP(rr, req)
	if rr.Code != http.StatusGone {
		t.Fatalf("status = %d, want 410", rr.Code)
	}
}

func TestGetQuote_not_found(t *testing.T) {
	h := pricinghttp.NewHandler(&fakeSvc{err: errors.Join(domain.ErrQuoteNotFound, errors.New("x"))}, &fakeHealth{})
	req := httptest.NewRequest(http.MethodGet, "/v1/quotes/missing", nil)
	req.SetPathValue("id", "missing")
	rr := httptest.NewRecorder()
	http.HandlerFunc(h.GetQuote).ServeHTTP(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rr.Code)
	}
}
