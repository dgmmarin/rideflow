package app_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"rideflow.io/pricing/internal/app"
	"rideflow.io/pricing/internal/domain"
	"rideflow.io/pricing/internal/ports"
)

// ---- fakes ------------------------------------------------------------------

type fakeQuoteRepo struct {
	store map[string]*domain.Quote
}

func (f *fakeQuoteRepo) Save(_ context.Context, q *domain.Quote, _ time.Duration) error {
	if f.store == nil {
		f.store = make(map[string]*domain.Quote)
	}
	cp := *q
	f.store[q.ID] = &cp
	return nil
}

func (f *fakeQuoteRepo) FindByID(_ context.Context, id string) (*domain.Quote, error) {
	if q, ok := f.store[id]; ok {
		return q, nil
	}
	return nil, domain.ErrQuoteNotFound
}

type fakeMaps struct {
	dist     int64
	duration int64
	err      error
}

func (f *fakeMaps) GetRoute(_ context.Context, _, _, _, _ float64) (*ports.RouteMetrics, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &ports.RouteMetrics{DistanceM: f.dist, DurationS: f.duration}, nil
}

type seqIDs struct{ n int }

func (g *seqIDs) New() string { g.n++; return fmt.Sprintf("q%04d", g.n) }

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

var baseTime = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func newSvc(repo *fakeQuoteRepo, maps ports.MapsClient) *app.PricingService {
	return app.NewPricingService(app.Deps{
		Quotes: repo,
		Maps:   maps,
		IDs:    &seqIDs{},
		Clock:  fixedClock{t: baseTime},
	})
}

// ---- tests ------------------------------------------------------------------

func TestCreateQuote_economy_fare(t *testing.T) {
	repo := &fakeQuoteRepo{}
	// economy: base=200, perKm=50, perMin=10 → 5000m + 720s → 200+250+120 = 570
	svc := newSvc(repo, &fakeMaps{dist: 5000, duration: 720})
	q, err := svc.CreateQuote(context.Background(), 0, 0, 1, 1, "economy")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if q.Fare.AmountMinor != 570 {
		t.Fatalf("fare = %d, want 570", q.Fare.AmountMinor)
	}
	if q.Fare.Currency != "USD" {
		t.Fatalf("currency = %s, want USD", q.Fare.Currency)
	}
}

func TestCreateQuote_assigns_id_and_expiry(t *testing.T) {
	repo := &fakeQuoteRepo{}
	svc := newSvc(repo, &fakeMaps{dist: 1000, duration: 60})
	q, err := svc.CreateQuote(context.Background(), 0, 0, 1, 1, "economy")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if q.ID == "" {
		t.Fatal("ID should be set")
	}
	wantExpiry := baseTime.Add(app.QuoteTTL)
	if !q.ExpiresAt.Equal(wantExpiry) {
		t.Fatalf("ExpiresAt = %v, want %v", q.ExpiresAt, wantExpiry)
	}
}

func TestCreateQuote_unknown_product(t *testing.T) {
	repo := &fakeQuoteRepo{}
	svc := newSvc(repo, &fakeMaps{dist: 1000, duration: 60})
	_, err := svc.CreateQuote(context.Background(), 0, 0, 1, 1, "spaceship")
	if !errors.Is(err, domain.ErrUnknownProduct) {
		t.Fatalf("want ErrUnknownProduct, got %v", err)
	}
}

func TestCreateQuote_maps_error_propagated(t *testing.T) {
	repo := &fakeQuoteRepo{}
	svc := newSvc(repo, &fakeMaps{err: errors.New("maps unavailable")})
	_, err := svc.CreateQuote(context.Background(), 0, 0, 1, 1, "economy")
	if err == nil {
		t.Fatal("expected error from maps, got nil")
	}
}

func TestCreateQuote_persisted(t *testing.T) {
	repo := &fakeQuoteRepo{}
	svc := newSvc(repo, &fakeMaps{dist: 1000, duration: 60})
	q, _ := svc.CreateQuote(context.Background(), 0, 0, 1, 1, "economy")
	if _, ok := repo.store[q.ID]; !ok {
		t.Fatal("quote not persisted in repo")
	}
}

func TestGetQuote_expired(t *testing.T) {
	repo := &fakeQuoteRepo{}
	svc := newSvc(repo, &fakeMaps{dist: 1000, duration: 60})
	q, _ := svc.CreateQuote(context.Background(), 0, 0, 1, 1, "economy")

	// Create a service with a clock far in the future.
	futureSvc := app.NewPricingService(app.Deps{
		Quotes: repo,
		Maps:   &fakeMaps{},
		IDs:    &seqIDs{},
		Clock:  fixedClock{t: baseTime.Add(10 * time.Minute)},
	})
	_, err := futureSvc.GetQuote(context.Background(), q.ID)
	if !errors.Is(err, domain.ErrQuoteExpired) {
		t.Fatalf("want ErrQuoteExpired, got %v", err)
	}
}

func TestCreateQuote_comfort_fare(t *testing.T) {
	repo := &fakeQuoteRepo{}
	// comfort: base=300, perKm=80, perMin=15 → 5000m+720s → 300+400+180=880
	svc := newSvc(repo, &fakeMaps{dist: 5000, duration: 720})
	q, err := svc.CreateQuote(context.Background(), 0, 0, 1, 1, "comfort")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if q.Fare.AmountMinor != 880 {
		t.Fatalf("comfort fare = %d, want 880", q.Fare.AmountMinor)
	}
}
