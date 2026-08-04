package nats

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/nats-io/nats.go"
	"rideflow.io/matching/internal/ports"
)

// OfferPublisher pushes ride offers to drivers over core NATS (Phase 4a).
// Subject: driver.offer.<driverID>. Core NATS (not JetStream) — offers are
// ephemeral and recoverable, matching the live-tracking transport (ADR-006).
type OfferPublisher struct{ nc *nats.Conn }

func NewOfferPublisher(nc *nats.Conn) *OfferPublisher { return &OfferPublisher{nc: nc} }

// OfferSubject returns the per-driver offer subject.
func OfferSubject(driverID string) string { return "driver.offer." + driverID }

// EncodeOfferEnvelope marshals the SSE `offer` envelope a driver stream forwards
// verbatim. Shared by live publishing and reconnect replay so both emit byte-for
// -byte identical frames.
func EncodeOfferEnvelope(n ports.OfferNotification) ([]byte, error) {
	envelope := map[string]any{
		"type": "offer",
		"data": map[string]any{
			"trip_id":      n.TripID,
			"pickup":       map[string]float64{"lat": n.PickupLat, "lng": n.PickupLng},
			"product_type": n.ProductType,
			"expires_at":   n.ExpiresAt.UTC().Format(time.RFC3339),
		},
	}
	return json.Marshal(envelope)
}

// PublishOffer emits the SSE envelope a driver stream forwards verbatim.
func (p *OfferPublisher) PublishOffer(_ context.Context, n ports.OfferNotification) error {
	b, err := EncodeOfferEnvelope(n)
	if err != nil {
		return fmt.Errorf("marshal offer: %w", err)
	}
	if err := p.nc.Publish(OfferSubject(n.DriverID), b); err != nil {
		return fmt.Errorf("publish offer: %w", err)
	}
	return nil
}
