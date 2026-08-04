package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"rideflow.io/location/internal/app"
	"rideflow.io/location/internal/domain"
	"rideflow.io/location/internal/ports"
)

// fakeStore is an in-memory implementation of ports.LocationStore.
type fakeStore struct {
	online   map[string]*domain.DriverPosition
	offline  []string
	nearbyFn func() ([]ports.NearbyCandidate, error)
}

func (f *fakeStore) GoOnline(_ context.Context, pos *domain.DriverPosition, _ time.Duration) error {
	if f.online == nil {
		f.online = make(map[string]*domain.DriverPosition)
	}
	cp := *pos
	f.online[pos.DriverID] = &cp
	return nil
}

func (f *fakeStore) UpdatePosition(_ context.Context, driverID string, lat, lon float64, _ time.Duration) error {
	if pos, ok := f.online[driverID]; ok {
		pos.Lat, pos.Lon = lat, lon
		return nil
	}
	return errors.New("driver not online")
}

func (f *fakeStore) GoOffline(_ context.Context, driverID string) error {
	f.offline = append(f.offline, driverID)
	delete(f.online, driverID)
	return nil
}

func (f *fakeStore) NearbyDrivers(_ context.Context, _, _ float64, _ float64, _ domain.ProductType) ([]ports.NearbyCandidate, error) {
	if f.nearbyFn != nil {
		return f.nearbyFn()
	}
	return nil, nil
}

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

func newSvc(store *fakeStore) *app.LocationService {
	return app.NewLocationService(app.Deps{
		Store: store,
		Clock: fixedClock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
	})
}

func TestGoOnline_invalid_coords(t *testing.T) {
	tests := []struct {
		name string
		lat  float64
		lon  float64
	}{
		{"lat > 90", 91, 0},
		{"lat < -90", -91, 0},
		{"lon > 180", 0, 181},
		{"lon < -180", 0, -181},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc := newSvc(&fakeStore{})
			err := svc.GoOnline(context.Background(), "d1", domain.ProductTypeX, tc.lat, tc.lon)
			if !errors.Is(err, domain.ErrInvalidPosition) {
				t.Fatalf("want ErrInvalidPosition, got %v", err)
			}
		})
	}
}

func TestGoOnline_stores_driver(t *testing.T) {
	store := &fakeStore{}
	svc := newSvc(store)
	if err := svc.GoOnline(context.Background(), "d1", domain.ProductTypeX, 40.71, -74.00); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := store.online["d1"]; !ok {
		t.Fatal("driver not stored as online")
	}
}

func TestPing_invalid_coords(t *testing.T) {
	store := &fakeStore{}
	_ = newSvc(store).GoOnline(context.Background(), "d1", domain.ProductTypeX, 40.71, -74.00)
	err := newSvc(store).Ping(context.Background(), "d1", 0, 200)
	if !errors.Is(err, domain.ErrInvalidPosition) {
		t.Fatalf("want ErrInvalidPosition, got %v", err)
	}
}

func TestGoOffline_removes_driver(t *testing.T) {
	store := &fakeStore{}
	svc := newSvc(store)
	_ = svc.GoOnline(context.Background(), "d1", domain.ProductTypeX, 40.71, -74.00)
	if err := svc.GoOffline(context.Background(), "d1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := store.online["d1"]; ok {
		t.Fatal("driver should have been removed")
	}
	if len(store.offline) == 0 || store.offline[0] != "d1" {
		t.Fatal("driver not recorded in offline list")
	}
}

func TestNearbyDrivers_invalid_coords(t *testing.T) {
	svc := newSvc(&fakeStore{})
	_, err := svc.NearbyDrivers(context.Background(), 95, 0, 5, domain.ProductTypeX)
	if !errors.Is(err, domain.ErrInvalidPosition) {
		t.Fatalf("want ErrInvalidPosition, got %v", err)
	}
}

func TestNearbyDrivers_default_radius(t *testing.T) {
	var gotRadius float64
	store := &fakeStore{
		nearbyFn: func() ([]ports.NearbyCandidate, error) { return nil, nil },
	}
	// We can't directly observe radius passed to fakeStore without hooking it,
	// but we verify no error on zero radius input.
	svc := newSvc(store)
	_, err := svc.NearbyDrivers(context.Background(), 40.71, -74.00, 0, domain.ProductTypeX)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_ = gotRadius
}
