package http_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	triphttp "rideflow.io/trip/internal/adapters/http"
	"rideflow.io/trip/internal/domain"
	"rideflow.io/pkg/oapitest"
)

func tripSpecPath() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "../../../../../api/openapi/trip-service.yaml")
}

// contractTrip returns a trip that satisfies all required spec fields.
func contractTrip() *domain.Trip {
	return &domain.Trip{
		ID:          "a1b2c3d4-0000-0000-0000-000000000001",
		RiderID:     "a1b2c3d4-0000-0000-0000-000000000002",
		State:       domain.TripStateRequested,
		ProductType: "economy",
		QuotedFare:  domain.Money{AmountMinor: 1250, Currency: "USD"},
		Pickup:      domain.Location{Lat: 37.7749, Lng: -122.4194},
		Dropoff:     domain.Location{Lat: 37.8044, Lng: -122.2712},
		RequestedAt: time.Now().UTC(),
	}
}

func newContractMux(svc triphttp.TripSvc) http.Handler {
	h := triphttp.NewHandler(svc, &fakeHealth{})
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/trips", h.CreateTrip)
	mux.HandleFunc("GET /v1/trips/{id}", h.GetTrip)
	mux.HandleFunc("POST /v1/trips/{id}/cancel", h.Cancel)
	return mux
}

func doTripPost(t *testing.T, srv *httptest.Server, path, body, userID string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, srv.URL+path, bytes.NewBufferString(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	if userID != "" {
		req.Header.Set("X-User-ID", userID)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func doTripGet(t *testing.T, srv *httptest.Server, path, userID string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, srv.URL+path, nil)
	require.NoError(t, err)
	if userID != "" {
		req.Header.Set("X-User-ID", userID)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

// TestContract_CreateTrip_201 verifies the 201 response body matches the Trip schema.
func TestContract_CreateTrip_201(t *testing.T) {
	v := oapitest.New(t, tripSpecPath())
	srv := httptest.NewServer(newContractMux(&fakeSvc{trip: contractTrip()}))
	defer srv.Close()

	resp := doTripPost(t, srv, "/v1/trips",
		`{"quote_id":"q-1","pickup":{"lat":37.77,"lng":-122.41},"dropoff":{"lat":37.80,"lng":-122.27}}`,
		"a1b2c3d4-0000-0000-0000-000000000002")

	specReq, _ := http.NewRequest(http.MethodPost, v.URL("/trips"), nil)
	v.ValidateResponse(t, specReq, resp)
}

// TestContract_GetTrip_200 verifies the 200 response body matches the Trip schema.
func TestContract_GetTrip_200(t *testing.T) {
	v := oapitest.New(t, tripSpecPath())
	srv := httptest.NewServer(newContractMux(&fakeSvc{trip: contractTrip()}))
	defer srv.Close()

	resp := doTripGet(t, srv, "/v1/trips/a1b2c3d4-0000-0000-0000-000000000001",
		"a1b2c3d4-0000-0000-0000-000000000002")

	specReq, _ := http.NewRequest(http.MethodGet,
		v.URL("/trips/a1b2c3d4-0000-0000-0000-000000000001"), nil)
	v.ValidateResponse(t, specReq, resp)
}

// TestContract_CancelTrip_200 verifies the cancel response body matches the Trip schema.
func TestContract_CancelTrip_200(t *testing.T) {
	cancelled := contractTrip()
	cancelled.State = domain.TripStateCancelled
	v := oapitest.New(t, tripSpecPath())
	srv := httptest.NewServer(newContractMux(&fakeSvc{trip: cancelled}))
	defer srv.Close()

	resp := doTripPost(t, srv, "/v1/trips/a1b2c3d4-0000-0000-0000-000000000001/cancel",
		`{}`, "a1b2c3d4-0000-0000-0000-000000000002")

	specReq, _ := http.NewRequest(http.MethodPost,
		v.URL("/trips/a1b2c3d4-0000-0000-0000-000000000001/cancel"), nil)
	v.ValidateResponse(t, specReq, resp)
}
