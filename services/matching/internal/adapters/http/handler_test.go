package http_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	matchinghttp "rideflow.io/matching/internal/adapters/http"
	"rideflow.io/matching/internal/domain"
)

type fakeSvc struct{ err error }

func (f *fakeSvc) AcceptOffer(_ context.Context, _, _ string) error  { return f.err }
func (f *fakeSvc) DeclineOffer(_ context.Context, _, _ string) error { return f.err }

func doRequest(handler http.Handler, method, path, userID string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if userID != "" {
		req.Header.Set("X-User-ID", userID)
	}
	req.SetPathValue("id", "trip-1")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	return rr
}

func TestAccept_ok(t *testing.T) {
	h := matchinghttp.NewHandler(&fakeSvc{})
	rr := doRequest(http.HandlerFunc(h.Accept), http.MethodPost, "/v1/trips/trip-1/accept", "d1")
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rr.Code, rr.Body)
	}
}

func TestAccept_no_user_id(t *testing.T) {
	h := matchinghttp.NewHandler(&fakeSvc{})
	rr := doRequest(http.HandlerFunc(h.Accept), http.MethodPost, "/v1/trips/trip-1/accept", "")
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rr.Code)
	}
}

func TestAccept_offer_not_found(t *testing.T) {
	h := matchinghttp.NewHandler(&fakeSvc{err: domain.ErrOfferNotFound})
	rr := doRequest(http.HandlerFunc(h.Accept), http.MethodPost, "/v1/trips/trip-1/accept", "d1")
	if rr.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rr.Code)
	}
}

func TestAccept_not_offered(t *testing.T) {
	h := matchinghttp.NewHandler(&fakeSvc{err: domain.ErrNotOffered})
	rr := doRequest(http.HandlerFunc(h.Accept), http.MethodPost, "/v1/trips/trip-1/accept", "d2")
	if rr.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rr.Code)
	}
}

func TestAccept_already_claimed_returns_409(t *testing.T) {
	h := matchinghttp.NewHandler(&fakeSvc{err: domain.ErrAlreadyClaimed})
	rr := doRequest(http.HandlerFunc(h.Accept), http.MethodPost, "/v1/trips/trip-1/accept", "d2")
	if rr.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", rr.Code)
	}
}

func TestDecline_ok(t *testing.T) {
	h := matchinghttp.NewHandler(&fakeSvc{})
	rr := doRequest(http.HandlerFunc(h.Decline), http.MethodPost, "/v1/trips/trip-1/decline", "d1")
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rr.Code, rr.Body)
	}
}
