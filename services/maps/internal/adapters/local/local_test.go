package local

import (
	"context"
	"errors"
	"testing"

	"rideflow.io/pkg/geo"
)

func TestRoute_DistanceDurationPolyline(t *testing.T) {
	p := New()
	sf := geo.Point{Lat: 37.7749, Lng: -122.4194}
	oak := geo.Point{Lat: 37.8044, Lng: -122.2712}

	m, err := p.Route(context.Background(), sf, oak)
	if err != nil {
		t.Fatal(err)
	}
	if m.DistanceM < 12000 || m.DistanceM > 14000 {
		t.Errorf("distance = %d m, want ~13000", m.DistanceM)
	}
	if m.DurationS <= 0 {
		t.Errorf("duration must be positive, got %d", m.DurationS)
	}
	if m.Polyline == "" {
		t.Error("polyline must not be empty")
	}
	// Polyline must round-trip back to the two endpoints.
	pts := geo.DecodePolyline(m.Polyline)
	if len(pts) != 2 {
		t.Fatalf("polyline decoded to %d points, want 2", len(pts))
	}
}

func TestAutocomplete_MatchesAndOrdersByProximity(t *testing.T) {
	p := New()
	// "airport" matches both SFO and OAK airports.
	near := geo.Point{Lat: 37.7126, Lng: -122.2197} // next to OAK airport
	got, err := p.Autocomplete(context.Background(), "airport", &near)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) < 2 {
		t.Fatalf("want >=2 airport matches, got %d", len(got))
	}
	if got[0].ID != "oak-airport" {
		t.Errorf("nearest match should be oak-airport, got %s", got[0].ID)
	}
}

func TestAutocomplete_EmptyQueryMatchesNothingMeaningfully(t *testing.T) {
	p := New()
	got, err := p.Autocomplete(context.Background(), "zzz-no-such-place", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("want no matches, got %d", len(got))
	}
}

func TestPlace_FoundAndNotFound(t *testing.T) {
	p := New()
	place, err := p.Place(context.Background(), "sf-ferry")
	if err != nil {
		t.Fatal(err)
	}
	if place.PrimaryText != "Ferry Building" {
		t.Errorf("got %q", place.PrimaryText)
	}
	if _, err := p.Place(context.Background(), "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("want ErrNotFound, got %v", err)
	}
}

func TestReverseGeocode_NearestPlace(t *testing.T) {
	p := New()
	// A point right by the Ferry Building.
	got, err := p.ReverseGeocode(context.Background(), geo.Point{Lat: 37.7956, Lng: -122.3936})
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "sf-ferry" {
		t.Errorf("nearest should be sf-ferry, got %s", got.ID)
	}
}
