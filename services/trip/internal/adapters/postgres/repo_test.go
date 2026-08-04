package postgres_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"rideflow.io/trip/internal/adapters/postgres"
	"rideflow.io/trip/internal/domain"
	"rideflow.io/trip/internal/migrate"
)

var testPool *pgxpool.Pool

func TestMain(m *testing.M) {
	ctx := context.Background()
	pg, err := tcpostgres.RunContainer(ctx,
		testcontainers.WithImage("postgis/postgis:16-3.4"),
		tcpostgres.WithDatabase("rideflow"),
		tcpostgres.WithUsername("t"),
		tcpostgres.WithPassword("t"),
		testcontainers.WithWaitStrategy(wait.ForListeningPort("5432/tcp")),
	)
	if err != nil {
		panic("start postgres: " + err.Error())
	}
	dsn, err := pg.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		panic(err)
	}
	testPool, err = pgxpool.New(ctx, dsn)
	if err != nil {
		panic(err)
	}
	if err := migrate.Run(ctx, testPool); err != nil {
		panic("migrations: " + err.Error())
	}

	code := m.Run()
	_ = pg.Terminate(ctx)
	os.Exit(code)
}

func newTrip(id, riderID string) *domain.Trip {
	return &domain.Trip{
		ID:          id,
		RiderID:     riderID,
		State:       domain.TripStateRequested,
		Pickup:      domain.Location{Lat: 40.71, Lng: -74.00},
		Dropoff:     domain.Location{Lat: 40.73, Lng: -73.99},
		ProductType: "economy",
		QuoteID:     "q-001",
		QuotedFare:  domain.Money{AmountMinor: 570, Currency: "USD"},
		RequestedAt: time.Now().UTC().Truncate(time.Microsecond),
	}
}

func TestCreateAndFind(t *testing.T) {
	repo := postgres.NewTripRepo(testPool)
	ctx := context.Background()

	trip := newTrip("trip-001", "rider-1")
	if err := repo.Create(ctx, trip); err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := repo.FindByID(ctx, "trip-001")
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if got.RiderID != "rider-1" {
		t.Fatalf("rider_id = %s, want rider-1", got.RiderID)
	}
	if got.State != domain.TripStateRequested {
		t.Fatalf("state = %s, want REQUESTED", got.State)
	}
	if got.QuotedFare.AmountMinor != 570 {
		t.Fatalf("fare = %d, want 570", got.QuotedFare.AmountMinor)
	}
}

func TestFindByID_NotFound(t *testing.T) {
	repo := postgres.NewTripRepo(testPool)
	_, err := repo.FindByID(context.Background(), "nonexistent")
	if !errors.Is(err, domain.ErrTripNotFound) {
		t.Fatalf("want ErrTripNotFound, got %v", err)
	}
}

func TestUpdate_StateTransition(t *testing.T) {
	repo := postgres.NewTripRepo(testPool)
	ctx := context.Background()

	trip := newTrip("trip-002", "rider-2")
	_ = repo.Create(ctx, trip)

	trip.State = domain.TripStateMatching
	if err := repo.Update(ctx, trip); err != nil {
		t.Fatalf("Update: %v", err)
	}

	got, _ := repo.FindByID(ctx, "trip-002")
	if got.State != domain.TripStateMatching {
		t.Fatalf("state = %s, want MATCHING", got.State)
	}
}

func TestAppendEvent(t *testing.T) {
	repo := postgres.NewTripRepo(testPool)
	ctx := context.Background()

	trip := newTrip("trip-003", "rider-3")
	_ = repo.Create(ctx, trip)

	ev := &domain.TripEvent{
		ID:      "ev-001",
		TripID:  "trip-003",
		Type:    "TripRequested",
		Payload: []byte(`{"trip_id":"trip-003"}`),
		At:      time.Now().UTC(),
	}
	if err := repo.AppendEvent(ctx, ev); err != nil {
		t.Fatalf("AppendEvent: %v", err)
	}
}
