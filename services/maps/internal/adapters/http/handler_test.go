package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"rideflow.io/maps/internal/adapters/local"
)

func newRouter() http.Handler {
	h := NewHandler(local.New())
	r := chi.NewRouter()
	r.Get("/v1/maps/route", h.Route)
	r.Get("/v1/maps/autocomplete", h.Autocomplete)
	r.Get("/v1/maps/place/{place_id}", h.Place)
	r.Get("/v1/maps/geocode", h.Geocode)
	return r
}

func TestRouteEndpoint_OK(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet,
		"/v1/maps/route?from_lat=37.7749&from_lng=-122.4194&to_lat=37.8044&to_lng=-122.2712", nil)
	newRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body struct {
		DistanceM int64  `json:"distance_m"`
		DurationS int64  `json:"duration_s"`
		Polyline  string `json:"polyline"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.DistanceM == 0 || body.DurationS == 0 || body.Polyline == "" {
		t.Errorf("incomplete route metrics: %+v", body)
	}
}

func TestRouteEndpoint_MissingParams(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/maps/route?from_lat=37.7", nil)
	newRouter().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestAutocompleteEndpoint_ShapeMatchesContract(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/maps/autocomplete?q=oakland", nil)
	newRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var out []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) == 0 {
		t.Fatal("expected at least one suggestion for 'oakland'")
	}
	for _, s := range out {
		for _, k := range []string{"place_id", "primary_text", "secondary_text"} {
			if _, ok := s[k]; !ok {
				t.Errorf("suggestion missing %q: %v", k, s)
			}
		}
	}
}

func TestAutocompleteEndpoint_RequiresQuery(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/maps/autocomplete", nil)
	newRouter().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestPlaceEndpoint_NotFound(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/maps/place/does-not-exist", nil)
	newRouter().ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}
