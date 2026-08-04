// Package nats implements NATS consumers for the rating service.
package nats

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/nats-io/nats.go"
	pkgevents "rideflow.io/pkg/events"
)

// RatingApp is the subset of app.RatingService the consumer needs.
type RatingApp interface {
	OpenRatingWindow(ctx context.Context, tripID string) error
}

// Subscribe creates a durable JetStream consumer for trip.TripCompleted (US-074).
func Subscribe(js nats.JetStreamContext, svc RatingApp) ([]*nats.Subscription, error) {
	sub, err := pkgevents.Subscribe(js, "trip.TripCompleted", "rating-trip-completed",
		func(_ context.Context, _ string, data []byte) error {
			var ev struct {
				TripID string `json:"trip_id"`
			}
			if err := json.Unmarshal(data, &ev); err != nil {
				slog.Error("TripCompleted decode", "err", err)
				return nil
			}
			return svc.OpenRatingWindow(context.Background(), ev.TripID)
		},
	)
	if err != nil {
		return nil, err
	}
	return []*nats.Subscription{sub}, nil
}
