package app_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"rideflow.io/matching/internal/app"
	"rideflow.io/matching/internal/domain"
	"rideflow.io/matching/internal/ports"
)

// ---- fakes ------------------------------------------------------------------

type fakeOfferStore struct {
	mu      sync.Mutex
	offers  map[string]*domain.Offer
	claims  map[string]string
	pending map[string]ports.OfferNotification // keyed by driverID
}

func newFakeOfferStore() *fakeOfferStore {
	return &fakeOfferStore{
		offers:  make(map[string]*domain.Offer),
		claims:  make(map[string]string),
		pending: make(map[string]ports.OfferNotification),
	}
}

func (f *fakeOfferStore) Save(_ context.Context, o *domain.Offer, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := *o
	cp.Candidates = append([]string{}, o.Candidates...)
	f.offers[o.TripID] = &cp
	return nil
}

func (f *fakeOfferStore) Load(_ context.Context, tripID string) (*domain.Offer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, ok := f.offers[tripID]
	if !ok {
		return nil, domain.ErrOfferNotFound
	}
	cp := *o
	cp.Candidates = append([]string{}, o.Candidates...)
	return &cp, nil
}

func (f *fakeOfferStore) Delete(_ context.Context, tripID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.offers, tripID)
	return nil
}

func (f *fakeOfferStore) Claim(_ context.Context, tripID, driverID string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, exists := f.claims[tripID]; exists {
		return false, nil
	}
	f.claims[tripID] = driverID
	return true, nil
}

func (f *fakeOfferStore) ClaimHolder(_ context.Context, tripID string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.claims[tripID], nil // "" if unclaimed
}

func (f *fakeOfferStore) SetPending(_ context.Context, n ports.OfferNotification, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pending[n.DriverID] = n
	return nil
}

func (f *fakeOfferStore) GetPending(_ context.Context, driverID string) (*ports.OfferNotification, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.pending[driverID]
	if !ok {
		return nil, nil
	}
	cp := n
	return &cp, nil
}

func (f *fakeOfferStore) ClearPending(_ context.Context, driverID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.pending, driverID)
	return nil
}

type fakeTripClient struct {
	startMatchingCalled int
	matchTripCalled     []string // driverIDs
	noDriversCalled     int
}

func (f *fakeTripClient) StartMatching(_ context.Context, _ string) error {
	f.startMatchingCalled++
	return nil
}

func (f *fakeTripClient) MatchTrip(_ context.Context, _ string, driverID string) error {
	f.matchTripCalled = append(f.matchTripCalled, driverID)
	return nil
}

func (f *fakeTripClient) NoDriversFound(_ context.Context, _ string) error {
	f.noDriversCalled++
	return nil
}

type fakeLocation struct {
	candidates []ports.Candidate
	err        error
}

func (f *fakeLocation) NearbyDrivers(_ context.Context, _, _ float64, _ float64, _ string) ([]ports.Candidate, error) {
	return f.candidates, f.err
}

type seqIDs struct{ n int }

func (g *seqIDs) New() string { g.n++; return fmt.Sprintf("id%04d", g.n) }

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

var baseTime = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func newSvc(offers *fakeOfferStore, trips *fakeTripClient, location *fakeLocation) *app.MatchingService {
	return app.NewMatchingService(app.Deps{
		Offers:   offers,
		Trips:    trips,
		Location: location,
		IDs:      &seqIDs{},
		Clock:    fixedClock{t: baseTime},
	})
}

// ---- tests ------------------------------------------------------------------

func TestProcessTripRequested_no_drivers(t *testing.T) {
	trips := &fakeTripClient{}
	svc := newSvc(newFakeOfferStore(), trips, &fakeLocation{candidates: nil})

	err := svc.ProcessTripRequested(context.Background(), "trip-1", 40.71, -74.00, "economy")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if trips.noDriversCalled != 1 {
		t.Fatalf("NoDriversFound call count = %d, want 1", trips.noDriversCalled)
	}
	if trips.startMatchingCalled != 0 {
		t.Fatalf("StartMatching should not be called when no drivers")
	}
}

func TestProcessTripRequested_with_drivers(t *testing.T) {
	offers := newFakeOfferStore()
	trips := &fakeTripClient{}
	location := &fakeLocation{
		candidates: []ports.Candidate{
			{DriverID: "d1", DistanceKm: 0.5},
			{DriverID: "d2", DistanceKm: 1.2},
		},
	}
	svc := newSvc(offers, trips, location)

	err := svc.ProcessTripRequested(context.Background(), "trip-1", 40.71, -74.00, "economy")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if trips.startMatchingCalled != 1 {
		t.Fatalf("StartMatching call count = %d, want 1", trips.startMatchingCalled)
	}
	offer, err := offers.Load(context.Background(), "trip-1")
	if err != nil {
		t.Fatalf("offer should be stored: %v", err)
	}
	if offer.DriverID != "d1" {
		t.Fatalf("first offer should go to d1, got %s", offer.DriverID)
	}
	if len(offer.Candidates) != 1 || offer.Candidates[0] != "d2" {
		t.Fatalf("remaining candidates should be [d2], got %v", offer.Candidates)
	}
}

func TestAcceptOffer_first_winner(t *testing.T) {
	offers := newFakeOfferStore()
	trips := &fakeTripClient{}
	svc := newSvc(offers, trips, &fakeLocation{})

	_ = offers.Save(context.Background(), &domain.Offer{
		TripID:    "trip-1",
		DriverID:  "d1",
		ExpiresAt: baseTime.Add(30 * time.Second),
	}, 30*time.Second)

	err := svc.AcceptOffer(context.Background(), "trip-1", "d1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(trips.matchTripCalled) != 1 || trips.matchTripCalled[0] != "d1" {
		t.Fatalf("MatchTrip should be called with d1, got %v", trips.matchTripCalled)
	}
}

func TestProcessTripRequested_idempotent_on_redelivery(t *testing.T) {
	// JetStream is at-least-once: a redelivered trip.requested must not create a
	// second offer, re-run StartMatching, or schedule a duplicate timeout.
	offers := newFakeOfferStore()
	trips := &fakeTripClient{}
	loc := &fakeLocation{candidates: []ports.Candidate{{DriverID: "d1"}, {DriverID: "d2"}}}
	svc := newSvc(offers, trips, loc)

	for i := 0; i < 2; i++ {
		if err := svc.ProcessTripRequested(context.Background(), "trip-r", 40.71, -74.00, "economy"); err != nil {
			t.Fatalf("delivery %d: unexpected error: %v", i, err)
		}
	}

	if trips.startMatchingCalled != 1 {
		t.Fatalf("StartMatching called %d times, want 1", trips.startMatchingCalled)
	}
	offer, err := offers.Load(context.Background(), "trip-r")
	if err != nil {
		t.Fatalf("offer should still exist: %v", err)
	}
	if offer.DriverID != "d1" {
		t.Fatalf("offer recipient should remain d1, got %s", offer.DriverID)
	}
}

func TestProcessTripRequested_skips_already_matched_trip(t *testing.T) {
	// After a trip is claimed (matched), a redelivered request is a no-op.
	offers := newFakeOfferStore()
	trips := &fakeTripClient{}
	loc := &fakeLocation{candidates: []ports.Candidate{{DriverID: "d1"}}}
	svc := newSvc(offers, trips, loc)
	_, _ = offers.Claim(context.Background(), "trip-m", "d1")

	if err := svc.ProcessTripRequested(context.Background(), "trip-m", 40.71, -74.00, "economy"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if trips.startMatchingCalled != 0 {
		t.Fatalf("StartMatching should not run for a matched trip, got %d", trips.startMatchingCalled)
	}
	if _, err := offers.Load(context.Background(), "trip-m"); !errors.Is(err, domain.ErrOfferNotFound) {
		t.Fatalf("no new offer should be created for a matched trip")
	}
}

func TestAcceptOffer_idempotent_retry_by_winner(t *testing.T) {
	// A driver's accept HTTP call may be retried after it already succeeded
	// (the offer is gone, but this driver holds the claim) → return success
	// without re-running MatchTrip (which is not idempotent on the trip side).
	offers := newFakeOfferStore()
	trips := &fakeTripClient{}
	svc := newSvc(offers, trips, &fakeLocation{})

	_ = offers.Save(context.Background(), &domain.Offer{
		TripID: "trip-1", DriverID: "d1", ExpiresAt: baseTime.Add(30 * time.Second),
	}, 30*time.Second)

	if err := svc.AcceptOffer(context.Background(), "trip-1", "d1"); err != nil {
		t.Fatalf("first accept: %v", err)
	}
	if err := svc.AcceptOffer(context.Background(), "trip-1", "d1"); err != nil {
		t.Fatalf("retried accept by winner should succeed, got %v", err)
	}
	if len(trips.matchTripCalled) != 1 {
		t.Fatalf("MatchTrip should run exactly once, got %d", len(trips.matchTripCalled))
	}
}

func TestAcceptOffer_after_match_other_driver_gets_not_found(t *testing.T) {
	// Once matched, a *different* driver accepting the (now gone) offer must not
	// be told they succeeded.
	offers := newFakeOfferStore()
	trips := &fakeTripClient{}
	svc := newSvc(offers, trips, &fakeLocation{})

	_ = offers.Save(context.Background(), &domain.Offer{
		TripID: "trip-1", DriverID: "d1", ExpiresAt: baseTime.Add(30 * time.Second),
	}, 30*time.Second)
	if err := svc.AcceptOffer(context.Background(), "trip-1", "d1"); err != nil {
		t.Fatalf("first accept: %v", err)
	}

	err := svc.AcceptOffer(context.Background(), "trip-1", "d2")
	if !errors.Is(err, domain.ErrOfferNotFound) {
		t.Fatalf("want ErrOfferNotFound for other driver after match, got %v", err)
	}
}

func TestPendingOffer_lifecycle_for_reconnect_replay(t *testing.T) {
	offers := newFakeOfferStore()
	trips := &fakeTripClient{}
	loc := &fakeLocation{candidates: []ports.Candidate{{DriverID: "d1"}, {DriverID: "d2"}}}
	svc := newSvc(offers, trips, loc)
	ctx := context.Background()

	// Offering d1 records a pending offer (so a reconnect can replay it).
	if err := svc.ProcessTripRequested(ctx, "trip-p", 40.71, -74.00, "economy"); err != nil {
		t.Fatalf("process: %v", err)
	}
	if n, _ := offers.GetPending(ctx, "d1"); n == nil || n.TripID != "trip-p" {
		t.Fatalf("d1 should have a pending offer for trip-p, got %+v", n)
	}

	// d1 declines → their pending offer clears and d2's is set.
	if err := svc.DeclineOffer(ctx, "trip-p", "d1"); err != nil {
		t.Fatalf("decline: %v", err)
	}
	if n, _ := offers.GetPending(ctx, "d1"); n != nil {
		t.Fatalf("d1 pending should be cleared after decline, got %+v", n)
	}
	if n, _ := offers.GetPending(ctx, "d2"); n == nil {
		t.Fatalf("d2 should now have a pending offer")
	}

	// d2 accepts → their pending offer clears.
	if err := svc.AcceptOffer(ctx, "trip-p", "d2"); err != nil {
		t.Fatalf("accept: %v", err)
	}
	if n, _ := offers.GetPending(ctx, "d2"); n != nil {
		t.Fatalf("d2 pending should be cleared after accept, got %+v", n)
	}
}

func TestAcceptOffer_concurrent_loser(t *testing.T) {
	// Simulate: offer still exists (concurrent race), but claim already taken by another driver.
	offers := newFakeOfferStore()
	trips := &fakeTripClient{}
	svc := newSvc(offers, trips, &fakeLocation{})

	_ = offers.Save(context.Background(), &domain.Offer{
		TripID:    "trip-conc",
		DriverID:  "d1",
		ExpiresAt: baseTime.Add(30 * time.Second),
	}, 30*time.Second)
	// Pre-set the claim to simulate another driver winning concurrently.
	_, _ = offers.Claim(context.Background(), "trip-conc", "d2")

	err := svc.AcceptOffer(context.Background(), "trip-conc", "d1")
	if !errors.Is(err, domain.ErrAlreadyClaimed) {
		t.Fatalf("want ErrAlreadyClaimed, got %v", err)
	}
	// Trip service should NOT be called.
	if len(trips.matchTripCalled) != 0 {
		t.Fatalf("MatchTrip should not be called for loser")
	}
}

func TestAcceptOffer_wrong_driver(t *testing.T) {
	offers := newFakeOfferStore()
	svc := newSvc(offers, &fakeTripClient{}, &fakeLocation{})

	_ = offers.Save(context.Background(), &domain.Offer{
		TripID:    "trip-1",
		DriverID:  "d1",
		ExpiresAt: baseTime.Add(30 * time.Second),
	}, 30*time.Second)

	err := svc.AcceptOffer(context.Background(), "trip-1", "d2")
	if !errors.Is(err, domain.ErrNotOffered) {
		t.Fatalf("want ErrNotOffered, got %v", err)
	}
}

func TestDeclineOffer_with_next_candidate(t *testing.T) {
	offers := newFakeOfferStore()
	trips := &fakeTripClient{}
	svc := newSvc(offers, trips, &fakeLocation{})

	_ = offers.Save(context.Background(), &domain.Offer{
		TripID:     "trip-1",
		DriverID:   "d1",
		Candidates: []string{"d2"},
		ExpiresAt:  baseTime.Add(30 * time.Second),
	}, 30*time.Second)

	err := svc.DeclineOffer(context.Background(), "trip-1", "d1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	offer, _ := offers.Load(context.Background(), "trip-1")
	if offer.DriverID != "d2" {
		t.Fatalf("next offer should go to d2, got %s", offer.DriverID)
	}
}

func TestDeclineOffer_no_more_candidates(t *testing.T) {
	offers := newFakeOfferStore()
	trips := &fakeTripClient{}
	svc := newSvc(offers, trips, &fakeLocation{})

	_ = offers.Save(context.Background(), &domain.Offer{
		TripID:     "trip-1",
		DriverID:   "d1",
		Candidates: nil,
		ExpiresAt:  baseTime.Add(30 * time.Second),
	}, 30*time.Second)

	err := svc.DeclineOffer(context.Background(), "trip-1", "d1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if trips.noDriversCalled != 1 {
		t.Fatalf("NoDriversFound call count = %d, want 1", trips.noDriversCalled)
	}
}
