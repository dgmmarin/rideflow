package redis_test

import (
	"context"
	"os"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	redisstore "rideflow.io/location/internal/adapters/redis"
	"rideflow.io/location/internal/domain"
)

var testRDB *goredis.Client

func TestMain(m *testing.M) {
	ctx := context.Background()
	req := testcontainers.ContainerRequest{
		Image:        "redis:7-alpine",
		ExposedPorts: []string{"6379/tcp"},
		WaitingFor:   wait.ForLog("Ready to accept connections"),
	}
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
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
	if err := testRDB.FlushAll(context.Background()).Err(); err != nil {
		t.Fatalf("flush: %v", err)
	}
}

func TestGoOnline_DriverAppearsInNearby(t *testing.T) {
	flush(t)
	ctx := context.Background()
	store := redisstore.NewStore(testRDB)

	pos, _ := domain.NewDriverPosition("d1", domain.ProductTypeX, 40.7128, -74.0060, time.Now())
	if err := store.GoOnline(ctx, pos, 30*time.Second); err != nil {
		t.Fatalf("GoOnline: %v", err)
	}

	candidates, err := store.NearbyDrivers(ctx, 40.7128, -74.0060, 1.0, domain.ProductTypeX)
	if err != nil {
		t.Fatalf("NearbyDrivers: %v", err)
	}
	if len(candidates) != 1 || candidates[0].DriverID != "d1" {
		t.Fatalf("want [d1], got %v", candidates)
	}
}

func TestUpdatePosition_MovesDriver(t *testing.T) {
	flush(t)
	ctx := context.Background()
	store := redisstore.NewStore(testRDB)

	pos, _ := domain.NewDriverPosition("d2", domain.ProductTypeX, 40.7128, -74.0060, time.Now())
	_ = store.GoOnline(ctx, pos, 30*time.Second)

	// Move driver far away from original point.
	if err := store.UpdatePosition(ctx, "d2", 51.5074, -0.1278, 30*time.Second); err != nil {
		t.Fatalf("UpdatePosition: %v", err)
	}

	// Should no longer appear near New York.
	candidates, _ := store.NearbyDrivers(ctx, 40.7128, -74.0060, 1.0, domain.ProductTypeX)
	for _, c := range candidates {
		if c.DriverID == "d2" {
			t.Fatal("d2 should not appear near New York after moving to London")
		}
	}

	// Should appear near London.
	candidates, _ = store.NearbyDrivers(ctx, 51.5074, -0.1278, 1.0, domain.ProductTypeX)
	found := false
	for _, c := range candidates {
		if c.DriverID == "d2" {
			found = true
		}
	}
	if !found {
		t.Fatal("d2 should appear near London")
	}
}

func TestGoOffline_RemovesFromNearby(t *testing.T) {
	flush(t)
	ctx := context.Background()
	store := redisstore.NewStore(testRDB)

	pos, _ := domain.NewDriverPosition("d3", domain.ProductTypeX, 40.7128, -74.0060, time.Now())
	_ = store.GoOnline(ctx, pos, 30*time.Second)
	if err := store.GoOffline(ctx, "d3"); err != nil {
		t.Fatalf("GoOffline: %v", err)
	}

	candidates, _ := store.NearbyDrivers(ctx, 40.7128, -74.0060, 1.0, domain.ProductTypeX)
	for _, c := range candidates {
		if c.DriverID == "d3" {
			t.Fatal("d3 should not appear after going offline")
		}
	}
}

func TestGoOffline_Idempotent(t *testing.T) {
	flush(t)
	ctx := context.Background()
	store := redisstore.NewStore(testRDB)

	// Driver never went online — should not error.
	if err := store.GoOffline(ctx, "d-never-online"); err != nil {
		t.Fatalf("GoOffline on non-existent driver: %v", err)
	}
}

func TestStaleDriver_NotReturnedInNearby(t *testing.T) {
	flush(t)
	ctx := context.Background()
	store := redisstore.NewStore(testRDB)

	pos, _ := domain.NewDriverPosition("d4", domain.ProductTypeX, 40.7128, -74.0060, time.Now())
	// Very short TTL — position key expires almost immediately.
	if err := store.GoOnline(ctx, pos, 100*time.Millisecond); err != nil {
		t.Fatalf("GoOnline: %v", err)
	}

	time.Sleep(250 * time.Millisecond) // let the online key expire

	candidates, _ := store.NearbyDrivers(ctx, 40.7128, -74.0060, 1.0, domain.ProductTypeX)
	for _, c := range candidates {
		if c.DriverID == "d4" {
			t.Fatal("stale driver d4 should not appear in nearby results")
		}
	}
}

func TestNearbyDrivers_ProductTypeFilter(t *testing.T) {
	flush(t)
	ctx := context.Background()
	store := redisstore.NewStore(testRDB)

	posX, _ := domain.NewDriverPosition("dx", domain.ProductTypeX, 40.7128, -74.0060, time.Now())
	posXL, _ := domain.NewDriverPosition("dxl", domain.ProductTypeXL, 40.7128, -74.0060, time.Now())
	_ = store.GoOnline(ctx, posX, 30*time.Second)
	_ = store.GoOnline(ctx, posXL, 30*time.Second)

	// Querying for X should only return dx.
	candidates, _ := store.NearbyDrivers(ctx, 40.7128, -74.0060, 1.0, domain.ProductTypeX)
	if len(candidates) != 1 || candidates[0].DriverID != "dx" {
		t.Fatalf("want [dx] for ProductTypeX, got %v", candidates)
	}

	// Querying for XL should only return dxl.
	candidates, _ = store.NearbyDrivers(ctx, 40.7128, -74.0060, 1.0, domain.ProductTypeXL)
	if len(candidates) != 1 || candidates[0].DriverID != "dxl" {
		t.Fatalf("want [dxl] for ProductTypeXL, got %v", candidates)
	}
}
