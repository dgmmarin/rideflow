// Package ports defines the maps service's driven interfaces and value types.
package ports

import (
	"context"

	"rideflow.io/pkg/geo"
)

// RouteMetrics describes a pickup→dropoff route.
type RouteMetrics struct {
	DistanceM int64  `json:"distance_m"`
	DurationS int64  `json:"duration_s"`
	Polyline  string `json:"polyline"`
}

// Place is a named, resolvable location.
type Place struct {
	ID            string  `json:"place_id"`
	PrimaryText   string  `json:"primary_text"`
	SecondaryText string  `json:"secondary_text"`
	Lat           float64 `json:"lat"`
	Lng           float64 `json:"lng"`
	Address       string  `json:"address"`
}

// Provider is a maps backend (local keyless default, or Google in prod).
type Provider interface {
	Route(ctx context.Context, from, to geo.Point) (RouteMetrics, error)
	Autocomplete(ctx context.Context, query string, near *geo.Point) ([]Place, error)
	Place(ctx context.Context, id string) (Place, error)
	Geocode(ctx context.Context, query string) (Place, error)
	ReverseGeocode(ctx context.Context, at geo.Point) (Place, error)
}
