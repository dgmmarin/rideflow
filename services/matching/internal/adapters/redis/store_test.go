package redis_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"rideflow.io/matching/internal/adapters/redis"
	"rideflow.io/matching/internal/domain"
	"rideflow.io/matching/internal/ports"
)

var testClient *goredis.Client

func TestMain(m *testing.M) {
	ctx := context.Background()
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "redis:7-alpine",
			ExposedPorts: []string{"6379/tcp"},
			WaitingFor:   wait.ForLog("Ready to accept connections"),
		},
		Started: true,
	})
	if err != nil {
		panic("start redis: " + err.Error())
	}
	host, _ := c.Host(ctx)
	port, _ := c.MappedPort(ctx, "6379")
	testClient = goredis.NewClient(&goredis.Options{
		Addr: fmt.Sprintf("%s:%s", host, port.Port()),
	})
	code := m.Run()
	_ = c.Terminate(ctx)
	os.Exit(code)
}

func newOffer(tripID, driverID string, candidates ...string) *domain.Offer {
	return &domain.Offer{
		TripID:     tripID,
		DriverID:   driverID,
		Candidates: candidates,
		ExpiresAt:  time.Now().UTC().Add(30 * time.Second),
	}
}

func TestSaveAndLoad(t *testing.T) {
	store := redis.NewOfferStore(testClient)
	ctx := context.Background()

	offer := newOffer("trip-1", "d1", "d2", "d3")
	if err := store.Save(ctx, offer, 30*time.Second); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := store.Load(ctx, "trip-1")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.DriverID != "d1" {
		t.Fatalf("driver_id = %s, want d1", got.DriverID)
	}
	if len(got.Candidates) != 2 {
		t.Fatalf("candidates len = %d, want 2", len(got.Candidates))
	}
}

func TestLoad_not_found(t *testing.T) {
	store := redis.NewOfferStore(testClient)
	_, err := store.Load(context.Background(), "nonexistent")
	if !errors.Is(err, domain.ErrOfferNotFound) {
		t.Fatalf("want ErrOfferNotFound, got %v", err)
	}
}

func TestDelete(t *testing.T) {
	store := redis.NewOfferStore(testClient)
	ctx := context.Background()

	_ = store.Save(ctx, newOffer("trip-del", "d1"), 30*time.Second)
	_ = store.Delete(ctx, "trip-del")

	_, err := store.Load(ctx, "trip-del")
	if !errors.Is(err, domain.ErrOfferNotFound) {
		t.Fatalf("offer should be deleted, got %v", err)
	}
}

func TestClaim_single_winner(t *testing.T) {
	store := redis.NewOfferStore(testClient)
	ctx := context.Background()

	// First claim wins.
	won, err := store.Claim(ctx, "trip-claim-1", "d1")
	if err != nil {
		t.Fatalf("Claim: %v", err)
	}
	if !won {
		t.Fatal("first claim should win")
	}

	// Second claim loses.
	won2, err := store.Claim(ctx, "trip-claim-1", "d2")
	if err != nil {
		t.Fatalf("Claim: %v", err)
	}
	if won2 {
		t.Fatal("second claim should lose")
	}
}

func TestPending_set_get_clear(t *testing.T) {
	store := redis.NewOfferStore(testClient)
	ctx := context.Background()

	// Absent → (nil, nil).
	got, err := store.GetPending(ctx, "drv-p")
	if err != nil {
		t.Fatalf("GetPending: %v", err)
	}
	if got != nil {
		t.Fatalf("no pending expected, got %+v", got)
	}

	n := ports.OfferNotification{
		TripID: "trip-p", DriverID: "drv-p",
		PickupLat: 37.77, PickupLng: -122.41, ProductType: "economy",
		ExpiresAt: time.Now().Add(30 * time.Second).UTC().Truncate(time.Second),
	}
	if err := store.SetPending(ctx, n, 30*time.Second); err != nil {
		t.Fatalf("SetPending: %v", err)
	}
	got, err = store.GetPending(ctx, "drv-p")
	if err != nil {
		t.Fatalf("GetPending: %v", err)
	}
	if got == nil || got.TripID != "trip-p" || got.ProductType != "economy" {
		t.Fatalf("roundtrip mismatch, got %+v", got)
	}

	if err := store.ClearPending(ctx, "drv-p"); err != nil {
		t.Fatalf("ClearPending: %v", err)
	}
	if got, _ := store.GetPending(ctx, "drv-p"); got != nil {
		t.Fatalf("pending should be cleared, got %+v", got)
	}
}

func TestClaimHolder(t *testing.T) {
	store := redis.NewOfferStore(testClient)
	ctx := context.Background()

	// Unclaimed → empty holder, no error.
	holder, err := store.ClaimHolder(ctx, "trip-holder-1")
	if err != nil {
		t.Fatalf("ClaimHolder: %v", err)
	}
	if holder != "" {
		t.Fatalf("unclaimed trip should have no holder, got %q", holder)
	}

	// After a winning claim, the holder is reported.
	if _, err := store.Claim(ctx, "trip-holder-1", "d1"); err != nil {
		t.Fatalf("Claim: %v", err)
	}
	holder, err = store.ClaimHolder(ctx, "trip-holder-1")
	if err != nil {
		t.Fatalf("ClaimHolder: %v", err)
	}
	if holder != "d1" {
		t.Fatalf("holder = %q, want d1", holder)
	}
}

func TestClaim_concurrent_only_one_wins(t *testing.T) {
	store := redis.NewOfferStore(testClient)
	ctx := context.Background()

	const N = 20
	wins := make([]bool, N)
	var wg sync.WaitGroup
	wg.Add(N)
	for i := 0; i < N; i++ {
		i := i
		go func() {
			defer wg.Done()
			won, _ := store.Claim(ctx, "trip-concurrent", fmt.Sprintf("d%d", i))
			wins[i] = won
		}()
	}
	wg.Wait()

	count := 0
	for _, w := range wins {
		if w {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("concurrent claims: %d winners, want exactly 1", count)
	}
}
