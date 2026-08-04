// Package local implements ports.Provider with deterministic, keyless logic:
// haversine distances, a fixed average speed, great-circle polylines, and a
// small seeded gazetteer. It makes dev and CI reproducible with no API key.
package local

import (
	"context"
	"errors"
	"sort"
	"strings"

	"rideflow.io/maps/internal/ports"
	"rideflow.io/pkg/geo"
)

// ErrNotFound is returned when a place cannot be resolved.
var ErrNotFound = errors.New("place not found")

// avgSpeedMPS is the assumed average speed (30 km/h) used to derive duration.
const avgSpeedMPS = 30000.0 / 3600.0

// gazetteer is a small set of seeded places around San Francisco / Oakland so
// autocomplete and geocode return stable, realistic results offline.
var gazetteer = []ports.Place{
	{ID: "sf-ferry", PrimaryText: "Ferry Building", SecondaryText: "San Francisco, CA", Lat: 37.7955, Lng: -122.3937, Address: "1 Ferry Building, San Francisco, CA"},
	{ID: "sf-union-sq", PrimaryText: "Union Square", SecondaryText: "San Francisco, CA", Lat: 37.7880, Lng: -122.4074, Address: "333 Post St, San Francisco, CA"},
	{ID: "sf-mission", PrimaryText: "Mission Dolores Park", SecondaryText: "San Francisco, CA", Lat: 37.7596, Lng: -122.4269, Address: "Dolores St & 19th St, San Francisco, CA"},
	{ID: "sf-airport", PrimaryText: "San Francisco International Airport", SecondaryText: "San Francisco, CA", Lat: 37.6213, Lng: -122.3790, Address: "SFO, San Francisco, CA"},
	{ID: "sf-ggp", PrimaryText: "Golden Gate Park", SecondaryText: "San Francisco, CA", Lat: 37.7694, Lng: -122.4862, Address: "Golden Gate Park, San Francisco, CA"},
	{ID: "oak-jack-london", PrimaryText: "Jack London Square", SecondaryText: "Oakland, CA", Lat: 37.7949, Lng: -122.2776, Address: "Jack London Sq, Oakland, CA"},
	{ID: "oak-downtown", PrimaryText: "Downtown Oakland", SecondaryText: "Oakland, CA", Lat: 37.8044, Lng: -122.2712, Address: "Broadway, Oakland, CA"},
	{ID: "oak-airport", PrimaryText: "Oakland International Airport", SecondaryText: "Oakland, CA", Lat: 37.7126, Lng: -122.2197, Address: "OAK, Oakland, CA"},
	{ID: "berk-campus", PrimaryText: "UC Berkeley", SecondaryText: "Berkeley, CA", Lat: 37.8719, Lng: -122.2585, Address: "UC Berkeley, Berkeley, CA"},
}

// Provider is the keyless local maps provider.
type Provider struct{}

// New returns a local provider.
func New() *Provider { return &Provider{} }

// Route returns haversine distance, a duration at avgSpeedMPS, and a two-point
// great-circle polyline.
func (p *Provider) Route(_ context.Context, from, to geo.Point) (ports.RouteMetrics, error) {
	dist := geo.HaversineM(from, to)
	return ports.RouteMetrics{
		DistanceM: int64(dist),
		DurationS: int64(dist / avgSpeedMPS),
		Polyline:  geo.EncodePolyline([]geo.Point{from, to}),
	}, nil
}

// Autocomplete returns gazetteer entries whose text matches query (case-insensitive
// substring). When near is set, results are ordered by proximity.
func (p *Provider) Autocomplete(_ context.Context, query string, near *geo.Point) ([]ports.Place, error) {
	q := strings.ToLower(strings.TrimSpace(query))
	var matches []ports.Place
	for _, place := range gazetteer {
		if strings.Contains(strings.ToLower(place.PrimaryText), q) ||
			strings.Contains(strings.ToLower(place.SecondaryText), q) {
			matches = append(matches, place)
		}
	}
	if near != nil {
		sort.SliceStable(matches, func(i, j int) bool {
			return geo.HaversineM(*near, geo.Point{Lat: matches[i].Lat, Lng: matches[i].Lng}) <
				geo.HaversineM(*near, geo.Point{Lat: matches[j].Lat, Lng: matches[j].Lng})
		})
	}
	return matches, nil
}

// Place resolves a gazetteer id.
func (p *Provider) Place(_ context.Context, id string) (ports.Place, error) {
	for _, place := range gazetteer {
		if place.ID == id {
			return place, nil
		}
	}
	return ports.Place{}, ErrNotFound
}

// Geocode returns the best gazetteer match for a free-text query.
func (p *Provider) Geocode(_ context.Context, query string) (ports.Place, error) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return ports.Place{}, ErrNotFound
	}
	for _, place := range gazetteer {
		if strings.Contains(strings.ToLower(place.PrimaryText), q) {
			return place, nil
		}
	}
	return ports.Place{}, ErrNotFound
}

// ReverseGeocode returns the nearest gazetteer place to at.
func (p *Provider) ReverseGeocode(_ context.Context, at geo.Point) (ports.Place, error) {
	best := -1
	var bestDist float64
	for i, place := range gazetteer {
		d := geo.HaversineM(at, geo.Point{Lat: place.Lat, Lng: place.Lng})
		if best == -1 || d < bestDist {
			best, bestDist = i, d
		}
	}
	if best == -1 {
		return ports.Place{}, ErrNotFound
	}
	return gazetteer[best], nil
}
