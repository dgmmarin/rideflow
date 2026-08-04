package geo

import (
	"math"
	"testing"
)

func TestEncodePolyline_GoogleReference(t *testing.T) {
	// The canonical example from Google's Encoded Polyline Algorithm Format docs.
	points := []Point{
		{Lat: 38.5, Lng: -120.2},
		{Lat: 40.7, Lng: -120.95},
		{Lat: 43.252, Lng: -126.453},
	}
	const want = `_p~iF~ps|U_ulLnnqC_mqNvxq` + "`@"

	got := EncodePolyline(points)
	if got != want {
		t.Fatalf("EncodePolyline = %q, want %q", got, want)
	}
}

func TestPolyline_RoundTrip(t *testing.T) {
	points := []Point{
		{Lat: 37.7749, Lng: -122.4194},
		{Lat: 37.8044, Lng: -122.2712},
		{Lat: 37.8716, Lng: -122.2727},
	}
	got := DecodePolyline(EncodePolyline(points))

	if len(got) != len(points) {
		t.Fatalf("round-trip length = %d, want %d", len(got), len(points))
	}
	for i := range points {
		if math.Abs(got[i].Lat-points[i].Lat) > 1e-5 ||
			math.Abs(got[i].Lng-points[i].Lng) > 1e-5 {
			t.Errorf("point %d = %v, want %v (within 1e-5)", i, got[i], points[i])
		}
	}
}

func TestHaversineM(t *testing.T) {
	// SF (Ferry Building) → Oakland (~13 km as the crow flies).
	sf := Point{Lat: 37.7749, Lng: -122.4194}
	oak := Point{Lat: 37.8044, Lng: -122.2712}

	d := HaversineM(sf, oak)
	if d < 12000 || d > 14000 {
		t.Fatalf("HaversineM = %.0f m, want ~13000 m", d)
	}
	if HaversineM(sf, sf) != 0 {
		t.Errorf("distance from a point to itself must be 0, got %v", HaversineM(sf, sf))
	}
}
