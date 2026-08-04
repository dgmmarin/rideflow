// Package app contains the matching-service use-cases.
package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"rideflow.io/matching/internal/domain"
	"rideflow.io/matching/internal/ports"
	"rideflow.io/pkg/metrics"
)

const (
	OfferTTL     = 30 * time.Second
	SearchRadius = 5.0 // km
)

// Deps collects all driven ports.
type Deps struct {
	Offers    ports.OfferStore
	Trips     ports.TripClient
	Location  ports.LocationClient
	Rating    ports.RatingClient   // nil → no reputation check
	Publisher ports.OfferPublisher // nil → no real-time offer push
	IDs       ports.IDGen
	Clock     ports.Clock
}

// MatchingService provides the driver-matching use-cases.
type MatchingService struct{ d Deps }

// publishOffer pushes an offer to its recipient driver. Fire-and-forget: a
// dropped push is recoverable, so its error does not fail matching.
func (s *MatchingService) publishOffer(ctx context.Context, o *domain.Offer) {
	n := ports.OfferNotification{
		TripID:      o.TripID,
		DriverID:    o.DriverID,
		PickupLat:   o.PickupLat,
		PickupLng:   o.PickupLng,
		ProductType: o.ProductType,
		ExpiresAt:   o.ExpiresAt,
	}
	// Record the outstanding offer so it can be replayed if the driver's SSE
	// stream reconnects within the offer window (Phase 5). Best-effort.
	_ = s.d.Offers.SetPending(ctx, n, OfferTTL)
	metrics.OfferEvent("published")
	if s.d.Publisher == nil {
		return
	}
	_ = s.d.Publisher.PublishOffer(ctx, n)
}

func NewMatchingService(d Deps) *MatchingService { return &MatchingService{d: d} }

// ProcessTripRequested is the handler for trip.requested NATS events (US-019, US-030, US-033).
func (s *MatchingService) ProcessTripRequested(ctx context.Context, tripID string, lat, lng float64, productType string) error {
	// Idempotency (Phase 5): JetStream delivers at-least-once, so the same
	// trip.requested can arrive more than once. Skip if the trip is already
	// matched (claim held) or already has an open offer — re-running would
	// double StartMatching (a non-idempotent state transition) and schedule a
	// duplicate timeout.
	if holder, err := s.d.Offers.ClaimHolder(ctx, tripID); err != nil {
		return err
	} else if holder != "" {
		return nil
	}
	if _, err := s.d.Offers.Load(ctx, tripID); err == nil {
		return nil // an offer is already open for this trip
	} else if !errors.Is(err, domain.ErrOfferNotFound) {
		return err
	}

	candidates, err := s.d.Location.NearbyDrivers(ctx, lat, lng, SearchRadius, productType)
	if err != nil {
		return err
	}
	// Filter low-reputation drivers (US-076).
	if s.d.Rating != nil {
		filtered := candidates[:0]
		for _, c := range candidates {
			ok, err := s.d.Rating.MeetsThreshold(ctx, c.DriverID)
			if err != nil {
				slog.Warn("reputation check failed, allowing driver", "driver_id", c.DriverID, "err", err)
				ok = true
			}
			if ok {
				filtered = append(filtered, c)
			}
		}
		candidates = filtered
	}

	if len(candidates) == 0 {
		metrics.OfferEvent("no_drivers")
		return s.d.Trips.NoDriversFound(ctx, tripID)
	}

	if err := s.d.Trips.StartMatching(ctx, tripID); err != nil {
		return err
	}

	driverIDs := make([]string, len(candidates))
	for i, c := range candidates {
		driverIDs[i] = c.DriverID
	}

	offer := &domain.Offer{
		TripID:      tripID,
		DriverID:    driverIDs[0],
		Candidates:  driverIDs[1:],
		PickupLat:   lat,
		PickupLng:   lng,
		ProductType: productType,
		ExpiresAt:   s.d.Clock.Now().Add(OfferTTL),
	}
	if err := s.d.Offers.Save(ctx, offer, OfferTTL); err != nil {
		return err
	}
	s.publishOffer(ctx, offer)

	s.scheduleTimeout(tripID, offer.ExpiresAt)
	return nil
}

// AcceptOffer handles a driver accepting the current offer for a trip (US-020, US-031).
func (s *MatchingService) AcceptOffer(ctx context.Context, tripID, driverID string) error {
	offer, err := s.d.Offers.Load(ctx, tripID)
	if errors.Is(err, domain.ErrOfferNotFound) {
		// The offer is gone. If this driver already won the claim, a duplicate
		// accept is being retried — report success without re-running MatchTrip
		// (which is not idempotent on the trip side).
		if holder, herr := s.d.Offers.ClaimHolder(ctx, tripID); herr != nil {
			return herr
		} else if holder == driverID {
			return nil
		}
		return domain.ErrOfferNotFound
	}
	if err != nil {
		return err
	}
	if offer.DriverID != driverID {
		return domain.ErrNotOffered
	}
	if offer.IsExpired(s.d.Clock.Now()) {
		return domain.ErrOfferNotFound
	}

	won, err := s.d.Offers.Claim(ctx, tripID, driverID)
	if err != nil {
		return err
	}
	if !won {
		// Someone holds the claim. If it's this same driver (a retry that raced
		// past Load), treat it as an idempotent success; otherwise they lost.
		if holder, herr := s.d.Offers.ClaimHolder(ctx, tripID); herr != nil {
			return herr
		} else if holder == driverID {
			return nil
		}
		return domain.ErrAlreadyClaimed
	}

	_ = s.d.Offers.Delete(ctx, tripID)
	_ = s.d.Offers.ClearPending(ctx, driverID) // no longer outstanding to this driver
	metrics.OfferEvent("accepted")
	return s.d.Trips.MatchTrip(ctx, tripID, driverID)
}

// DeclineOffer handles a driver declining the current offer for a trip (US-032).
func (s *MatchingService) DeclineOffer(ctx context.Context, tripID, driverID string) error {
	offer, err := s.d.Offers.Load(ctx, tripID)
	if errors.Is(err, domain.ErrOfferNotFound) {
		return nil // already resolved
	}
	if err != nil {
		return err
	}
	if offer.DriverID != driverID {
		return nil // not addressed to this driver, ignore
	}
	metrics.OfferEvent("declined")
	return s.offerNext(ctx, tripID, offer)
}

// offerExpired is called by the timeout goroutine when an offer TTL elapses.
func (s *MatchingService) offerExpired(tripID string) {
	ctx := context.Background()
	offer, err := s.d.Offers.Load(ctx, tripID)
	if errors.Is(err, domain.ErrOfferNotFound) {
		return // already resolved (accepted by winner)
	}
	if err != nil {
		slog.Error("offer expiry load", "trip_id", tripID, "err", err)
		return
	}
	metrics.OfferEvent("expired")
	if err := s.offerNext(ctx, tripID, offer); err != nil {
		slog.Error("offer expiry next", "trip_id", tripID, "err", err)
	}
}

// offerNext tries the next candidate or declares no drivers.
func (s *MatchingService) offerNext(ctx context.Context, tripID string, current *domain.Offer) error {
	// The offer is leaving the current driver (declined / timed out), so it is no
	// longer outstanding to them — don't replay it if they reconnect.
	_ = s.d.Offers.ClearPending(ctx, current.DriverID)
	if len(current.Candidates) == 0 {
		_ = s.d.Offers.Delete(ctx, tripID)
		metrics.OfferEvent("no_drivers")
		return s.d.Trips.NoDriversFound(ctx, tripID)
	}
	next := &domain.Offer{
		TripID:      tripID,
		DriverID:    current.Candidates[0],
		Candidates:  current.Candidates[1:],
		PickupLat:   current.PickupLat,
		PickupLng:   current.PickupLng,
		ProductType: current.ProductType,
		ExpiresAt:   s.d.Clock.Now().Add(OfferTTL),
	}
	if err := s.d.Offers.Save(ctx, next, OfferTTL); err != nil {
		return err
	}
	s.publishOffer(ctx, next)
	s.scheduleTimeout(tripID, next.ExpiresAt)
	return nil
}

func (s *MatchingService) scheduleTimeout(tripID string, deadline time.Time) {
	go func() {
		timer := time.NewTimer(time.Until(deadline))
		defer timer.Stop()
		<-timer.C
		s.offerExpired(tripID)
	}()
}
