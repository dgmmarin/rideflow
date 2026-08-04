// Package http exposes the maps service over HTTP per api/openapi/maps-service.yaml.
package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"rideflow.io/maps/internal/adapters/local"
	"rideflow.io/maps/internal/ports"
	"rideflow.io/pkg/geo"
)

// Handler serves the maps endpoints backed by a ports.Provider.
type Handler struct {
	provider ports.Provider
}

func NewHandler(provider ports.Provider) *Handler {
	return &Handler{provider: provider}
}

func (h *Handler) Healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) Readyz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Route handles GET /v1/maps/route.
func (h *Handler) Route(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	fromLat, ok1 := parseFloat(q.Get("from_lat"))
	fromLng, ok2 := parseFloat(q.Get("from_lng"))
	toLat, ok3 := parseFloat(q.Get("to_lat"))
	toLng, ok4 := parseFloat(q.Get("to_lng"))
	if !(ok1 && ok2 && ok3 && ok4) {
		writeError(w, http.StatusBadRequest, "from_lat, from_lng, to_lat, to_lng are required")
		return
	}

	metrics, err := h.provider.Route(r.Context(),
		geo.Point{Lat: fromLat, Lng: fromLng}, geo.Point{Lat: toLat, Lng: toLng})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, metrics)
}

type suggestion struct {
	PlaceID       string `json:"place_id"`
	PrimaryText   string `json:"primary_text"`
	SecondaryText string `json:"secondary_text"`
}

// Autocomplete handles GET /v1/maps/autocomplete.
func (h *Handler) Autocomplete(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	query := q.Get("q")
	if query == "" {
		writeError(w, http.StatusBadRequest, "q is required")
		return
	}
	var near *geo.Point
	if lat, ok1 := parseFloat(q.Get("lat")); ok1 {
		if lng, ok2 := parseFloat(q.Get("lng")); ok2 {
			near = &geo.Point{Lat: lat, Lng: lng}
		}
	}

	places, err := h.provider.Autocomplete(r.Context(), query, near)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]suggestion, 0, len(places))
	for _, p := range places {
		out = append(out, suggestion{PlaceID: p.ID, PrimaryText: p.PrimaryText, SecondaryText: p.SecondaryText})
	}
	writeJSON(w, http.StatusOK, out)
}

type location struct {
	Lat     float64 `json:"lat"`
	Lng     float64 `json:"lng"`
	Address string  `json:"address,omitempty"`
}

// Place handles GET /v1/maps/place/{place_id}.
func (h *Handler) Place(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("place_id")
	p, err := h.provider.Place(r.Context(), id)
	if err != nil {
		if errors.Is(err, local.ErrNotFound) {
			writeError(w, http.StatusNotFound, "unknown place_id")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, location{Lat: p.Lat, Lng: p.Lng, Address: p.Address})
}

// Geocode handles GET /v1/maps/geocode — forward (?q=) or reverse (?lat=&lng=).
func (h *Handler) Geocode(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var (
		p   ports.Place
		err error
	)
	switch {
	case q.Get("q") != "":
		p, err = h.provider.Geocode(r.Context(), q.Get("q"))
	default:
		lat, ok1 := parseFloat(q.Get("lat"))
		lng, ok2 := parseFloat(q.Get("lng"))
		if !ok1 || !ok2 {
			writeError(w, http.StatusBadRequest, "provide q, or both lat and lng")
			return
		}
		p, err = h.provider.ReverseGeocode(r.Context(), geo.Point{Lat: lat, Lng: lng})
	}
	if err != nil {
		if errors.Is(err, local.ErrNotFound) {
			writeError(w, http.StatusBadRequest, "no match for query")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, location{Lat: p.Lat, Lng: p.Lng, Address: p.Address})
}

func parseFloat(s string) (float64, bool) {
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError emits the house error envelope {code, message}.
func writeError(w http.ResponseWriter, status int, msg string) {
	code := "internal_error"
	switch status {
	case http.StatusBadRequest:
		code = "bad_request"
	case http.StatusNotFound:
		code = "not_found"
	}
	writeJSON(w, status, map[string]string{"code": code, "message": msg})
}
