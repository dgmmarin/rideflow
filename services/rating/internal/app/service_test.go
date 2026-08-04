package app_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"rideflow.io/rating/internal/app"
	"rideflow.io/rating/internal/domain"
	"rideflow.io/rating/internal/ports"
)

// ---- fakes ------------------------------------------------------------------

type fakeRatings struct {
	ratings []*domain.Rating
}

func (f *fakeRatings) Create(_ context.Context, r *domain.Rating) error {
	f.ratings = append(f.ratings, r)
	return nil
}

func (f *fakeRatings) ExistsByTripAndRater(_ context.Context, tripID, raterID string) (bool, error) {
	for _, r := range f.ratings {
		if r.TripID == tripID && r.RaterID == raterID {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeRatings) ListByRatee(_ context.Context, rateeID string, limit int) ([]*domain.Rating, error) {
	var out []*domain.Rating
	for _, r := range f.ratings {
		if r.RateeID == rateeID {
			out = append(out, r)
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

type fakeWindowStore struct {
	open map[string]bool
}

func (f *fakeWindowStore) Open(_ context.Context, tripID string, _ time.Time) error {
	if f.open == nil {
		f.open = make(map[string]bool)
	}
	f.open[tripID] = true
	return nil
}

func (f *fakeWindowStore) IsOpen(_ context.Context, tripID string) (bool, error) {
	return f.open[tripID], nil
}

type fakeEvents struct{}

func (f *fakeEvents) Publish(_ context.Context, _ string, _ []byte) error { return nil }

type seqIDs struct{ n int }

func (g *seqIDs) New() string { g.n++; return fmt.Sprintf("id%04d", g.n) }

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

var baseTime = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func newSvc(ratings *fakeRatings, windows *fakeWindowStore) *app.RatingService {
	return app.NewRatingService(app.Deps{
		Ratings: ratings,
		Windows: windows,
		Events:  &fakeEvents{},
		IDs:     &seqIDs{},
		Clock:   fixedClock{t: baseTime},
	})
}

// ---- tests ------------------------------------------------------------------

func TestOpenAndSubmit_ok(t *testing.T) {
	ratings := &fakeRatings{}
	windows := &fakeWindowStore{}
	svc := newSvc(ratings, windows)
	ctx := context.Background()

	_ = svc.OpenRatingWindow(ctx, "trip-1")
	r, err := svc.SubmitRating(ctx, "trip-1", "rider-1", "driver-1", 5, "great ride")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r.Score != 5 {
		t.Fatalf("score = %d, want 5", r.Score)
	}
}

func TestSubmit_window_closed(t *testing.T) {
	svc := newSvc(&fakeRatings{}, &fakeWindowStore{})
	ctx := context.Background()
	_, err := svc.SubmitRating(ctx, "trip-X", "rider-1", "driver-1", 5, "")
	if err != domain.ErrWindowClosed {
		t.Fatalf("want ErrWindowClosed, got %v", err)
	}
}

func TestSubmit_already_rated(t *testing.T) {
	ratings := &fakeRatings{}
	windows := &fakeWindowStore{}
	svc := newSvc(ratings, windows)
	ctx := context.Background()

	_ = svc.OpenRatingWindow(ctx, "trip-2")
	_, _ = svc.SubmitRating(ctx, "trip-2", "rider-1", "driver-1", 4, "ok")
	_, err := svc.SubmitRating(ctx, "trip-2", "rider-1", "driver-1", 5, "again")
	if err != domain.ErrAlreadyRated {
		t.Fatalf("want ErrAlreadyRated, got %v", err)
	}
}

func TestSubmit_invalid_score(t *testing.T) {
	ratings := &fakeRatings{}
	windows := &fakeWindowStore{}
	svc := newSvc(ratings, windows)
	ctx := context.Background()

	_ = svc.OpenRatingWindow(ctx, "trip-3")
	_, err := svc.SubmitRating(ctx, "trip-3", "rider-1", "driver-1", 6, "")
	if err != domain.ErrInvalidScore {
		t.Fatalf("want ErrInvalidScore, got %v", err)
	}
}

func TestReputation_rolling_average(t *testing.T) {
	ratings := &fakeRatings{}
	windows := &fakeWindowStore{}
	svc := newSvc(ratings, windows)
	ctx := context.Background()

	// Add 3 ratings for driver-1
	_ = svc.OpenRatingWindow(ctx, "t1")
	_, _ = svc.SubmitRating(ctx, "t1", "r1", "driver-1", 4, "")
	_ = svc.OpenRatingWindow(ctx, "t2")
	_, _ = svc.SubmitRating(ctx, "t2", "r2", "driver-1", 5, "")
	_ = svc.OpenRatingWindow(ctx, "t3")
	_, _ = svc.SubmitRating(ctx, "t3", "r3", "driver-1", 3, "")

	rep, err := svc.GetReputation(ctx, "driver-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// (4+5+3)/3 = 4.0
	if rep.AverageScore != 4.0 {
		t.Fatalf("average = %f, want 4.0", rep.AverageScore)
	}
	if !rep.MeetsThreshold() {
		t.Fatal("should meet threshold with 4.0 average")
	}
}

func TestReputation_low_score_blocked(t *testing.T) {
	ratings := &fakeRatings{}
	windows := &fakeWindowStore{}
	svc := newSvc(ratings, windows)
	ctx := context.Background()

	for i := 1; i <= 5; i++ {
		tripID := fmt.Sprintf("trip-%d", i)
		raterID := fmt.Sprintf("rider-%d", i)
		_ = svc.OpenRatingWindow(ctx, tripID)
		_, _ = svc.SubmitRating(ctx, tripID, raterID, "bad-driver", 1, "terrible")
	}

	rep, err := svc.GetReputation(ctx, "bad-driver")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rep.MeetsThreshold() {
		t.Fatal("should not meet threshold with 1.0 average")
	}
}

func TestReputation_new_driver_passes(t *testing.T) {
	svc := newSvc(&fakeRatings{}, &fakeWindowStore{})
	rep, err := svc.GetReputation(context.Background(), "new-driver")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !rep.MeetsThreshold() {
		t.Fatal("new driver should pass threshold")
	}
}

// compile-time check that fakeWindowStore satisfies ports.WindowStore
var _ ports.WindowStore = (*fakeWindowStore)(nil)
