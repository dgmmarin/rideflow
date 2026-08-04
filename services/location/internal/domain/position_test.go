package domain_test

import (
	"testing"
	"time"

	"rideflow.io/location/internal/domain"
)

func TestNewDriverPosition_valid(t *testing.T) {
	tests := []struct {
		name string
		lat  float64
		lon  float64
	}{
		{"origin", 0, 0},
		{"north pole boundary", 90, 0},
		{"south pole boundary", -90, 0},
		{"date line east", 0, 180},
		{"date line west", 0, -180},
		{"city", 40.7128, -74.0060},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := domain.NewDriverPosition("d1", domain.ProductTypeX, tc.lat, tc.lon, time.Now())
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestNewDriverPosition_invalid(t *testing.T) {
	tests := []struct {
		name string
		lat  float64
		lon  float64
	}{
		{"lat too high", 91, 0},
		{"lat too low", -91, 0},
		{"lon too high", 0, 181},
		{"lon too low", 0, -181},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := domain.NewDriverPosition("d1", domain.ProductTypeX, tc.lat, tc.lon, time.Now())
			if err == nil {
				t.Fatal("expected ErrInvalidPosition, got nil")
			}
		})
	}
}
