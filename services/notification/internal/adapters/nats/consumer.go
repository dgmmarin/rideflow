// Package nats consumes trip events to trigger push notifications.
package nats

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/nats-io/nats.go"
	pkgevents "rideflow.io/pkg/events"
)

// NotifyApp is the subset of app.NotificationService the consumer needs.
type NotifyApp interface {
	NotifyUser(ctx context.Context, userID, idempotentKey, title, body string, data map[string]string)
}

// Subscribe creates durable JetStream consumers for trip events (US-078, US-079).
func Subscribe(js nats.JetStreamContext, svc NotifyApp) ([]*nats.Subscription, error) {
	var subs []*nats.Subscription

	// Notify rider when trip is matched (US-078).
	s1, err := pkgevents.Subscribe(js, "trip.TripMatched", "notification-trip-matched",
		func(_ context.Context, _ string, data []byte) error {
			var ev struct {
				TripID   string `json:"trip_id"`
				RiderID  string `json:"rider_id"`
				DriverID string `json:"driver_id"`
			}
			if err := json.Unmarshal(data, &ev); err != nil {
				slog.Error("TripMatched decode", "err", err)
				return nil
			}
			if ev.RiderID == "" {
				return nil
			}
			svc.NotifyUser(context.Background(), ev.RiderID,
				fmt.Sprintf("trip.TripMatched.%s", ev.TripID),
				"Driver on the way!",
				"Your driver has been matched and is heading to you.",
				map[string]string{"trip_id": ev.TripID, "event": "matched"})
			return nil
		},
	)
	if err != nil {
		return nil, err
	}
	subs = append(subs, s1)

	// Notify rider when trip completes (US-078).
	s2, err := pkgevents.Subscribe(js, "trip.TripCompleted", "notification-trip-completed",
		func(_ context.Context, _ string, data []byte) error {
			var ev struct {
				TripID  string `json:"trip_id"`
				RiderID string `json:"rider_id"`
			}
			if err := json.Unmarshal(data, &ev); err != nil {
				slog.Error("TripCompleted decode", "err", err)
				return nil
			}
			if ev.RiderID == "" {
				return nil
			}
			svc.NotifyUser(context.Background(), ev.RiderID,
				fmt.Sprintf("trip.TripCompleted.%s", ev.TripID),
				"Trip completed!",
				"Your trip is complete. Please rate your driver.",
				map[string]string{"trip_id": ev.TripID, "event": "completed"})
			return nil
		},
	)
	if err != nil {
		return nil, err
	}
	subs = append(subs, s2)

	// Notify rider when no drivers are found.
	s3, err := pkgevents.Subscribe(js, "trip.TripNoDrivers", "notification-trip-no-drivers",
		func(_ context.Context, _ string, data []byte) error {
			var ev struct {
				TripID  string `json:"trip_id"`
				RiderID string `json:"rider_id"`
			}
			if err := json.Unmarshal(data, &ev); err != nil {
				slog.Error("TripNoDrivers decode", "err", err)
				return nil
			}
			if ev.RiderID == "" {
				return nil
			}
			svc.NotifyUser(context.Background(), ev.RiderID,
				fmt.Sprintf("trip.TripNoDrivers.%s", ev.TripID),
				"No drivers available",
				"We couldn't find a driver nearby. Please try again.",
				map[string]string{"trip_id": ev.TripID, "event": "no_drivers"})
			return nil
		},
	)
	if err != nil {
		return nil, err
	}
	subs = append(subs, s3)

	return subs, nil
}
