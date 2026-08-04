package app_test

import (
	"context"
	"testing"
	"time"

	"rideflow.io/location/internal/app"
	"rideflow.io/location/internal/domain"
	"rideflow.io/location/internal/ports"
)

type fakePublisher struct{ events []ports.DriverPositionEvent }

func (f *fakePublisher) PublishPosition(_ context.Context, ev ports.DriverPositionEvent) error {
	f.events = append(f.events, ev)
	return nil
}

func newSvcWithPublisher(store *fakeStore, pub ports.PositionPublisher) *app.LocationService {
	return app.NewLocationService(app.Deps{
		Store:     store,
		Clock:     fixedClock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
		Publisher: pub,
	})
}

func TestPing_relays_position(t *testing.T) {
	store := &fakeStore{}
	pub := &fakePublisher{}
	svc := newSvcWithPublisher(store, pub)

	if err := svc.GoOnline(context.Background(), "d1", domain.ProductTypeX, 40.71, -74.00); err != nil {
		t.Fatalf("go online: %v", err)
	}
	if err := svc.Ping(context.Background(), "d1", 40.72, -74.01); err != nil {
		t.Fatalf("ping: %v", err)
	}

	// GoOnline publishes the initial position, Ping publishes the update.
	if len(pub.events) != 2 {
		t.Fatalf("want 2 published positions, got %d", len(pub.events))
	}
	last := pub.events[1]
	if last.DriverID != "d1" || last.Lat != 40.72 || last.Lng != -74.01 {
		t.Errorf("unexpected relayed event: %+v", last)
	}
}

func TestPing_invalid_position_does_not_publish(t *testing.T) {
	store := &fakeStore{}
	pub := &fakePublisher{}
	svc := newSvcWithPublisher(store, pub)
	_ = svc.GoOnline(context.Background(), "d1", domain.ProductTypeX, 40.71, -74.00)
	pub.events = nil // discard the GoOnline event

	_ = svc.Ping(context.Background(), "d1", 0, 999) // invalid lon

	if len(pub.events) != 0 {
		t.Fatalf("invalid ping must not publish, got %d events", len(pub.events))
	}
}
