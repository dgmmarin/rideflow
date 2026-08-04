package redis_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	pricingredis "rideflow.io/pricing/internal/adapters/redis"
	"rideflow.io/pricing/internal/domain"
)

var testRDB *goredis.Client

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
	testRDB = goredis.NewClient(&goredis.Options{Addr: host + ":" + port.Port()})

	code := m.Run()
	_ = c.Terminate(ctx)
	os.Exit(code)
}

func flush(t *testing.T) {
	t.Helper()
	testRDB.FlushAll(context.Background())
}

func TestSaveAndFind(t *testing.T) {
	flush(t)
	ctx := context.Background()
	repo := pricingredis.NewQuoteRepo(testRDB)

	q := &domain.Quote{
		ID:              "q001",
		ProductType:     "economy",
		DistanceM:       5000,
		DurationS:       720,
		Fare:            domain.Money{AmountMinor: 570, Currency: "USD"},
		SurgeMultiplier: 1.0,
		ExpiresAt:       time.Now().UTC().Add(5 * time.Minute),
		CreatedAt:       time.Now().UTC(),
	}
	if err := repo.Save(ctx, q, 5*time.Minute); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := repo.FindByID(ctx, "q001")
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if got.Fare.AmountMinor != 570 {
		t.Fatalf("fare = %d, want 570", got.Fare.AmountMinor)
	}
	if got.ProductType != "economy" {
		t.Fatalf("product_type = %s, want economy", got.ProductType)
	}
}

func TestFindByID_NotFound(t *testing.T) {
	flush(t)
	repo := pricingredis.NewQuoteRepo(testRDB)
	_, err := repo.FindByID(context.Background(), "nonexistent")
	if !errors.Is(err, domain.ErrQuoteNotFound) {
		t.Fatalf("want ErrQuoteNotFound, got %v", err)
	}
}

func TestSave_TTLExpiry(t *testing.T) {
	flush(t)
	ctx := context.Background()
	repo := pricingredis.NewQuoteRepo(testRDB)

	q := &domain.Quote{
		ID:          "q-short",
		ProductType: "economy",
		Fare:        domain.Money{AmountMinor: 200, Currency: "USD"},
		ExpiresAt:   time.Now().UTC().Add(100 * time.Millisecond),
		CreatedAt:   time.Now().UTC(),
	}
	_ = repo.Save(ctx, q, 100*time.Millisecond)

	time.Sleep(250 * time.Millisecond)

	_, err := repo.FindByID(ctx, "q-short")
	if !errors.Is(err, domain.ErrQuoteNotFound) {
		t.Fatalf("want ErrQuoteNotFound after TTL expiry, got %v", err)
	}
}
