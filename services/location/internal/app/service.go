// Package app contains the location-service use-cases.
package app

import (
	"context"
	"fmt"
	"time"

	"rideflow.io/location/internal/domain"
	"rideflow.io/location/internal/ports"
)

// PositionTTL is how long a position stays "online" without a fresh ping.
// Drivers are removed from nearby queries once this window lapses (US-026).
const PositionTTL = 30 * time.Second

// Deps holds all driven ports.
type Deps struct {
	Store     ports.LocationStore
	Clock     ports.Clock
	Publisher ports.PositionPublisher // optional; nil disables live position relay
}

// LocationService orchestrates driver presence and geospatial queries.
type LocationService struct{ d Deps }

func NewLocationService(d Deps) *LocationService { return &LocationService{d: d} }

// relayPosition publishes a live position for rider tracking (ADR-006).
// Fire-and-forget: a dropped position is harmless (the next ping follows in
// seconds), so its error is not surfaced to the caller.
func (s *LocationService) relayPosition(ctx context.Context, driverID string, lat, lon float64) {
	if s.d.Publisher == nil {
		return
	}
	_ = s.d.Publisher.PublishPosition(ctx, ports.DriverPositionEvent{
		DriverID: driverID, Lat: lat, Lng: lon, At: s.d.Clock.Now(),
	})
}

// GoOnline makes the driver discoverable and records their initial position (US-023).
func (s *LocationService) GoOnline(ctx context.Context, driverID string, pt domain.ProductType, lat, lon float64) error {
	pos, err := domain.NewDriverPosition(driverID, pt, lat, lon, s.d.Clock.Now())
	if err != nil {
		return err
	}
	if err := s.d.Store.GoOnline(ctx, pos, PositionTTL); err != nil {
		return fmt.Errorf("go online: %w", err)
	}
	s.relayPosition(ctx, driverID, lat, lon)
	return nil
}

// Ping updates the driver's recorded position and resets the staleness TTL (US-024, US-026).
func (s *LocationService) Ping(ctx context.Context, driverID string, lat, lon float64) error {
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return domain.ErrInvalidPosition
	}
	if err := s.d.Store.UpdatePosition(ctx, driverID, lat, lon, PositionTTL); err != nil {
		return fmt.Errorf("ping: %w", err)
	}
	s.relayPosition(ctx, driverID, lat, lon)
	return nil
}

// GoOffline removes the driver from discovery (US-025).
func (s *LocationService) GoOffline(ctx context.Context, driverID string) error {
	if err := s.d.Store.GoOffline(ctx, driverID); err != nil {
		return fmt.Errorf("go offline: %w", err)
	}
	return nil
}

// NearbyDrivers returns online drivers within radiusKm of the pickup point (US-027–US-029).
func (s *LocationService) NearbyDrivers(ctx context.Context, lat, lon float64, radiusKm float64, pt domain.ProductType) ([]ports.NearbyCandidate, error) {
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return nil, domain.ErrInvalidPosition
	}
	if radiusKm <= 0 {
		radiusKm = 5.0
	}
	candidates, err := s.d.Store.NearbyDrivers(ctx, lat, lon, radiusKm, pt)
	if err != nil {
		return nil, fmt.Errorf("nearby drivers: %w", err)
	}
	return candidates, nil
}
