package app_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"rideflow.io/trip/internal/app"
	"rideflow.io/trip/internal/domain"
	"rideflow.io/trip/internal/ports"
)

// ---- fakes ------------------------------------------------------------------

type fakeTripRepo struct {
	trips  map[string]*domain.Trip
	events []*domain.TripEvent
}

func (f *fakeTripRepo) Create(_ context.Context, t *domain.Trip) error {
	if f.trips == nil {
		f.trips = make(map[string]*domain.Trip)
	}
	cp := *t
	f.trips[t.ID] = &cp
	return nil
}

func (f *fakeTripRepo) Update(_ context.Context, t *domain.Trip) error {
	if _, ok := f.trips[t.ID]; !ok {
		return errors.New("not found")
	}
	cp := *t
	f.trips[t.ID] = &cp
	return nil
}

func (f *fakeTripRepo) FindByID(_ context.Context, id string) (*domain.Trip, error) {
	if t, ok := f.trips[id]; ok {
		cp := *t
		return &cp, nil
	}
	return nil, domain.ErrTripNotFound
}

func (f *fakeTripRepo) AppendEvent(_ context.Context, e *domain.TripEvent) error {
	f.events = append(f.events, e)
	return nil
}

func (f *fakeTripRepo) ListEvents(_ context.Context, tripID string) ([]*domain.TripEvent, error) {
	var out []*domain.TripEvent
	for _, e := range f.events {
		if e.TripID == tripID {
			out = append(out, e)
		}
	}
	return out, nil
}

type fakePricing struct {
	info      *ports.QuoteInfo
	err       error
	finalFare domain.Money
}

func (f *fakePricing) GetQuote(_ context.Context, _ string) (*ports.QuoteInfo, error) {
	return f.info, f.err
}

func (f *fakePricing) GetFinalFare(_ context.Context, _ string, _, _ int64) (domain.Money, error) {
	if f.finalFare.Currency != "" {
		return f.finalFare, nil
	}
	if f.info != nil {
		return f.info.Fare, nil
	}
	return domain.Money{}, f.err
}

type fakeEvents struct{ published []string }

func (f *fakeEvents) Publish(_ context.Context, subject string, _ []byte) error {
	f.published = append(f.published, subject)
	return nil
}

type seqIDs struct{ n int }

func (g *seqIDs) New() string { g.n++; return fmt.Sprintf("id%04d", g.n) }

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

var baseTime = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func goodQuote() *ports.QuoteInfo {
	return &ports.QuoteInfo{
		ID:          "q001",
		ProductType: "economy",
		Fare:        domain.Money{AmountMinor: 570, Currency: "USD"},
	}
}

func newSvc(repo *fakeTripRepo, pricing ports.PricingClient, events *fakeEvents) *app.TripService {
	return app.NewTripService(app.Deps{
		Trips:   repo,
		Pricing: pricing,
		Events:  events,
		IDs:     &seqIDs{},
		Clock:   fixedClock{t: baseTime},
	})
}

// ---- tests ------------------------------------------------------------------

func TestCreateTrip_ok(t *testing.T) {
	repo := &fakeTripRepo{}
	events := &fakeEvents{}
	svc := newSvc(repo, &fakePricing{info: goodQuote()}, events)

	pickup := domain.Location{Lat: 40.71, Lng: -74.00}
	dropoff := domain.Location{Lat: 40.73, Lng: -73.99}

	trip, err := svc.CreateTrip(context.Background(), "rider-1", "q001", pickup, dropoff)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if trip.State != domain.TripStateRequested {
		t.Fatalf("state = %s, want REQUESTED", trip.State)
	}
	if trip.RiderID != "rider-1" {
		t.Fatalf("rider_id = %s, want rider-1", trip.RiderID)
	}
	if trip.QuotedFare.AmountMinor != 570 {
		t.Fatalf("quoted_fare = %d, want 570", trip.QuotedFare.AmountMinor)
	}
	if len(events.published) == 0 || events.published[0] != "trip.requested" {
		t.Fatalf("event not published; got %v", events.published)
	}
}

func TestCreateTrip_invalid_quote(t *testing.T) {
	repo := &fakeTripRepo{}
	svc := newSvc(repo, &fakePricing{err: errors.New("expired")}, &fakeEvents{})

	_, err := svc.CreateTrip(context.Background(), "rider-1", "q-bad", domain.Location{}, domain.Location{})
	if !errors.Is(err, domain.ErrQuoteInvalid) {
		t.Fatalf("want ErrQuoteInvalid, got %v", err)
	}
}

func TestCreateTrip_persisted(t *testing.T) {
	repo := &fakeTripRepo{}
	svc := newSvc(repo, &fakePricing{info: goodQuote()}, &fakeEvents{})
	trip, _ := svc.CreateTrip(context.Background(), "r1", "q1", domain.Location{}, domain.Location{})
	if _, ok := repo.trips[trip.ID]; !ok {
		t.Fatal("trip not persisted")
	}
}

func TestCreateTrip_event_appended(t *testing.T) {
	repo := &fakeTripRepo{}
	svc := newSvc(repo, &fakePricing{info: goodQuote()}, &fakeEvents{})
	_, _ = svc.CreateTrip(context.Background(), "r1", "q1", domain.Location{}, domain.Location{})
	if len(repo.events) == 0 {
		t.Fatal("no events appended")
	}
	if repo.events[0].Type != "TripRequested" {
		t.Fatalf("event type = %s, want TripRequested", repo.events[0].Type)
	}
}

func TestGetTrip_forbidden(t *testing.T) {
	repo := &fakeTripRepo{}
	svc := newSvc(repo, &fakePricing{info: goodQuote()}, &fakeEvents{})
	trip, _ := svc.CreateTrip(context.Background(), "rider-1", "q1", domain.Location{}, domain.Location{})

	_, err := svc.GetTrip(context.Background(), trip.ID, "stranger")
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("want ErrForbidden, got %v", err)
	}
}

func TestCompleteTrip_sets_final_fare(t *testing.T) {
	repo := &fakeTripRepo{}
	events := &fakeEvents{}
	svc := newSvc(repo, &fakePricing{info: goodQuote()}, events)
	trip, _ := svc.CreateTrip(context.Background(), "rider-1", "q1", domain.Location{}, domain.Location{})
	_, _ = svc.StartMatching(context.Background(), trip.ID)
	_, _ = svc.MatchTrip(context.Background(), trip.ID, "driver-1")
	_, _ = svc.Advance(context.Background(), trip.ID, "driver-1", domain.TripStateArriving, "TripArriving", nil)
	_, _ = svc.Advance(context.Background(), trip.ID, "driver-1", domain.TripStateInProgress, "TripInProgress", nil)

	got, err := svc.CompleteTrip(context.Background(), trip.ID, "driver-1")
	if err != nil {
		t.Fatalf("CompleteTrip: %v", err)
	}
	if got.State != domain.TripStateCompleted {
		t.Fatalf("state = %s, want COMPLETED", got.State)
	}
	if got.FinalFare.AmountMinor != 570 {
		t.Fatalf("final_fare = %d, want 570", got.FinalFare.AmountMinor)
	}
}

func TestCompleteTrip_emits_event(t *testing.T) {
	repo := &fakeTripRepo{}
	events := &fakeEvents{}
	svc := newSvc(repo, &fakePricing{info: goodQuote()}, events)
	trip, _ := svc.CreateTrip(context.Background(), "rider-1", "q1", domain.Location{}, domain.Location{})
	_, _ = svc.StartMatching(context.Background(), trip.ID)
	_, _ = svc.MatchTrip(context.Background(), trip.ID, "driver-1")
	_, _ = svc.Advance(context.Background(), trip.ID, "driver-1", domain.TripStateArriving, "TripArriving", nil)
	_, _ = svc.Advance(context.Background(), trip.ID, "driver-1", domain.TripStateInProgress, "TripInProgress", nil)
	_, _ = svc.CompleteTrip(context.Background(), trip.ID, "driver-1")

	found := false
	for _, sub := range events.published {
		if sub == "trip.TripCompleted" {
			found = true
		}
	}
	if !found {
		t.Fatalf("TripCompleted event not published; got %v", events.published)
	}
}

func TestCancelTrip_before_match_no_fee(t *testing.T) {
	repo := &fakeTripRepo{}
	svc := newSvc(repo, &fakePricing{info: goodQuote()}, &fakeEvents{})
	trip, _ := svc.CreateTrip(context.Background(), "rider-1", "q1", domain.Location{}, domain.Location{})

	got, err := svc.CancelTrip(context.Background(), trip.ID, "rider-1")
	if err != nil {
		t.Fatalf("CancelTrip: %v", err)
	}
	if got.State != domain.TripStateCancelled {
		t.Fatalf("state = %s, want CANCELLED", got.State)
	}
	if got.FinalFare.AmountMinor != 0 {
		t.Fatalf("cancellation fee should be 0 before match, got %d", got.FinalFare.AmountMinor)
	}
}

func TestCancelTrip_after_match_rider_pays_fee(t *testing.T) {
	repo := &fakeTripRepo{}
	svc := newSvc(repo, &fakePricing{info: goodQuote()}, &fakeEvents{})
	trip, _ := svc.CreateTrip(context.Background(), "rider-1", "q1", domain.Location{}, domain.Location{})
	_, _ = svc.StartMatching(context.Background(), trip.ID)
	_, _ = svc.MatchTrip(context.Background(), trip.ID, "driver-1")

	got, err := svc.CancelTrip(context.Background(), trip.ID, "rider-1")
	if err != nil {
		t.Fatalf("CancelTrip: %v", err)
	}
	if got.FinalFare.AmountMinor != domain.CancellationFeeMinor {
		t.Fatalf("fee = %d, want %d", got.FinalFare.AmountMinor, domain.CancellationFeeMinor)
	}
}

func TestCancelTrip_driver_cancel_no_fee(t *testing.T) {
	repo := &fakeTripRepo{}
	svc := newSvc(repo, &fakePricing{info: goodQuote()}, &fakeEvents{})
	trip, _ := svc.CreateTrip(context.Background(), "rider-1", "q1", domain.Location{}, domain.Location{})
	_, _ = svc.StartMatching(context.Background(), trip.ID)
	_, _ = svc.MatchTrip(context.Background(), trip.ID, "driver-1")

	got, err := svc.CancelTrip(context.Background(), trip.ID, "driver-1")
	if err != nil {
		t.Fatalf("CancelTrip: %v", err)
	}
	if got.FinalFare.AmountMinor != 0 {
		t.Fatalf("driver cancel should have no fee, got %d", got.FinalFare.AmountMinor)
	}
}

func TestAdvance_legal(t *testing.T) {
	repo := &fakeTripRepo{}
	events := &fakeEvents{}
	svc := newSvc(repo, &fakePricing{info: goodQuote()}, events)
	trip, _ := svc.CreateTrip(context.Background(), "rider-1", "q1", domain.Location{}, domain.Location{})

	got, err := svc.Advance(context.Background(), trip.ID, "rider-1", domain.TripStateMatching, "TripMatching", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.State != domain.TripStateMatching {
		t.Fatalf("state = %s, want MATCHING", got.State)
	}
}

func TestStartMatching_ok(t *testing.T) {
	repo := &fakeTripRepo{}
	svc := newSvc(repo, &fakePricing{info: goodQuote()}, &fakeEvents{})
	trip, _ := svc.CreateTrip(context.Background(), "rider-1", "q1", domain.Location{}, domain.Location{})

	got, err := svc.StartMatching(context.Background(), trip.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.State != domain.TripStateMatching {
		t.Fatalf("state = %s, want MATCHING", got.State)
	}
}

func TestMatchTrip_sets_driver(t *testing.T) {
	repo := &fakeTripRepo{}
	svc := newSvc(repo, &fakePricing{info: goodQuote()}, &fakeEvents{})
	trip, _ := svc.CreateTrip(context.Background(), "rider-1", "q1", domain.Location{}, domain.Location{})
	_, _ = svc.StartMatching(context.Background(), trip.ID)

	got, err := svc.MatchTrip(context.Background(), trip.ID, "driver-99")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.State != domain.TripStateMatched {
		t.Fatalf("state = %s, want MATCHED", got.State)
	}
	if got.DriverID != "driver-99" {
		t.Fatalf("driver_id = %s, want driver-99", got.DriverID)
	}
}

func TestNoDriversFound_ok(t *testing.T) {
	repo := &fakeTripRepo{}
	events := &fakeEvents{}
	svc := newSvc(repo, &fakePricing{info: goodQuote()}, events)
	trip, _ := svc.CreateTrip(context.Background(), "rider-1", "q1", domain.Location{}, domain.Location{})
	_, _ = svc.StartMatching(context.Background(), trip.ID)

	got, err := svc.NoDriversFound(context.Background(), trip.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.State != domain.TripStateNoDrivers {
		t.Fatalf("state = %s, want NO_DRIVERS", got.State)
	}
}

func TestAdvance_illegal_transition(t *testing.T) {
	repo := &fakeTripRepo{}
	svc := newSvc(repo, &fakePricing{info: goodQuote()}, &fakeEvents{})
	trip, _ := svc.CreateTrip(context.Background(), "rider-1", "q1", domain.Location{}, domain.Location{})

	_, err := svc.Advance(context.Background(), trip.ID, "rider-1", domain.TripStateCompleted, "TripCompleted", nil)
	if !errors.Is(err, domain.ErrIllegalTransition) {
		t.Fatalf("want ErrIllegalTransition, got %v", err)
	}
}
