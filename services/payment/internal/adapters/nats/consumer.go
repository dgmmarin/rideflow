// Package nats implements NATS consumers that trigger payment workflows.
package nats

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/nats-io/nats.go"
	"rideflow.io/payment/internal/domain"
	pkgevents "rideflow.io/pkg/events"
)

// PaymentApp is the subset of app.PaymentService the consumers need.
type PaymentApp interface {
	PreAuthorize(ctx context.Context, tripID, riderID string, amount domain.Money) (*domain.Authorization, error)
	CapturePayment(ctx context.Context, tripID string, finalAmount domain.Money) error
	ChargeCancellationFee(ctx context.Context, tripID string, fee domain.Money) error
}

// Subscribe creates durable JetStream consumers that trigger payment workflows.
func Subscribe(js nats.JetStreamContext, svc PaymentApp) ([]*nats.Subscription, error) {
	var subs []*nats.Subscription

	// Pre-authorize when matching starts.
	s1, err := pkgevents.Subscribe(js, "trip.TripMatching", "payment-trip-matching",
		func(_ context.Context, _ string, data []byte) error {
			var ev struct {
				TripID  string `json:"trip_id"`
				RiderID string `json:"rider_id"`
				Fare    struct {
					AmountMinor int64  `json:"amount_minor"`
					Currency    string `json:"currency"`
				} `json:"quoted_fare"`
			}
			if err := json.Unmarshal(data, &ev); err != nil {
				slog.Error("TripMatching decode", "err", err)
				return nil
			}
			if ev.Fare.AmountMinor == 0 {
				return nil
			}
			ctx := context.Background()
			if _, err := svc.PreAuthorize(ctx, ev.TripID, ev.RiderID,
				domain.Money{AmountMinor: ev.Fare.AmountMinor, Currency: ev.Fare.Currency}); err != nil {
				slog.Warn("PreAuthorize failed", "trip_id", ev.TripID, "err", err)
				return err
			}
			return nil
		},
	)
	if err != nil {
		return nil, err
	}
	subs = append(subs, s1)

	// Capture when trip completes.
	s2, err := pkgevents.Subscribe(js, "trip.TripCompleted", "payment-trip-completed",
		func(_ context.Context, _ string, data []byte) error {
			var ev struct {
				TripID         string `json:"trip_id"`
				FinalFareMinor int64  `json:"final_fare_minor"`
				Currency       string `json:"currency"`
			}
			if err := json.Unmarshal(data, &ev); err != nil {
				slog.Error("TripCompleted decode", "err", err)
				return nil
			}
			ctx := context.Background()
			if err := svc.CapturePayment(ctx, ev.TripID,
				domain.Money{AmountMinor: ev.FinalFareMinor, Currency: ev.Currency}); err != nil {
				slog.Error("CapturePayment failed", "trip_id", ev.TripID, "err", err)
				return err
			}
			return nil
		},
	)
	if err != nil {
		return nil, err
	}
	subs = append(subs, s2)

	// Charge cancellation fee when trip is cancelled.
	s3, err := pkgevents.Subscribe(js, "trip.TripCancelled", "payment-trip-cancelled",
		func(_ context.Context, _ string, data []byte) error {
			var ev struct {
				TripID   string `json:"trip_id"`
				FeeMinor int64  `json:"fee_minor"`
				Currency string `json:"currency"`
			}
			if err := json.Unmarshal(data, &ev); err != nil {
				slog.Error("TripCancelled decode", "err", err)
				return nil
			}
			if ev.FeeMinor == 0 {
				return nil
			}
			ctx := context.Background()
			if err := svc.ChargeCancellationFee(ctx, ev.TripID,
				domain.Money{AmountMinor: ev.FeeMinor, Currency: ev.Currency}); err != nil {
				slog.Warn("ChargeCancellationFee failed", "trip_id", ev.TripID, "err", err)
				return err
			}
			return nil
		},
	)
	if err != nil {
		return nil, err
	}
	subs = append(subs, s3)

	return subs, nil
}
