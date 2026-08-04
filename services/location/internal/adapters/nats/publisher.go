// Package nats implements ports.PositionPublisher over core NATS.
//
// Positions are published to location.driver.<driverID> as ephemeral core-NATS
// messages (not JetStream) — at-most-once is acceptable for live tracking and
// keeps the durable streams free of high-frequency GPS data (ADR-006).
package nats

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/nats-io/nats.go"
	"rideflow.io/location/internal/ports"
)

// Publisher publishes driver positions to core NATS.
type Publisher struct {
	nc *nats.Conn
}

func NewPublisher(nc *nats.Conn) *Publisher { return &Publisher{nc: nc} }

// SubjectFor returns the per-driver position subject.
func SubjectFor(driverID string) string { return "location.driver." + driverID }

type positionMessage struct {
	DriverID string  `json:"driver_id"`
	Lat      float64 `json:"lat"`
	Lng      float64 `json:"lng"`
	At       string  `json:"at"`
}

// PublishPosition emits a single position update.
func (p *Publisher) PublishPosition(_ context.Context, ev ports.DriverPositionEvent) error {
	data, err := json.Marshal(positionMessage{
		DriverID: ev.DriverID,
		Lat:      ev.Lat,
		Lng:      ev.Lng,
		At:       ev.At.UTC().Format(time.RFC3339),
	})
	if err != nil {
		return fmt.Errorf("marshal position: %w", err)
	}
	if err := p.nc.Publish(SubjectFor(ev.DriverID), data); err != nil {
		return fmt.Errorf("publish position: %w", err)
	}
	return nil
}
