// Package nats implements the NATS consumer for trip.requested events.
package nats

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/nats-io/nats.go"
	pkgevents "rideflow.io/pkg/events"
)

// MatchingApp is the subset of app.MatchingService the consumer needs.
type MatchingApp interface {
	ProcessTripRequested(ctx context.Context, tripID string, lat, lng float64, productType string) error
}

type tripRequestedEvent struct {
	TripID      string  `json:"trip_id"`
	RiderID     string  `json:"rider_id"`
	PickupLat   float64 `json:"pickup_lat"`
	PickupLng   float64 `json:"pickup_lng"`
	ProductType string  `json:"product_type"`
}

// Subscribe creates a durable JetStream consumer for trip.requested.
func Subscribe(js nats.JetStreamContext, svc MatchingApp) (*nats.Subscription, error) {
	return pkgevents.Subscribe(js, "trip.requested", "matching-trip-requested",
		func(_ context.Context, _ string, data []byte) error {
			var ev tripRequestedEvent
			if err := json.Unmarshal(data, &ev); err != nil {
				slog.Error("trip.requested decode", "err", err)
				return nil // bad payload — don't redeliver
			}
			return svc.ProcessTripRequested(context.Background(), ev.TripID, ev.PickupLat, ev.PickupLng, ev.ProductType)
		},
	)
}
