// Location service — composition root.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/kelseyhightower/envconfig"
	natsgo "github.com/nats-io/nats.go"
	goredis "github.com/redis/go-redis/v9"

	locationhttp "rideflow.io/location/internal/adapters/http"
	locationnats "rideflow.io/location/internal/adapters/nats"
	redisstore "rideflow.io/location/internal/adapters/redis"
	"rideflow.io/location/internal/app"
	"rideflow.io/location/internal/ports"
	pkgmetrics "rideflow.io/pkg/metrics"
	"rideflow.io/pkg/trace"
)

type config struct {
	Addr     string `envconfig:"ADDR"      default:":8080"`
	RedisURL string `envconfig:"REDIS_URL" required:"true"`
	NATSURL  string `envconfig:"NATS_URL"  default:""`
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		healthcheck()
		return
	}

	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	var cfg config
	if err := envconfig.Process("", &cfg); err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}

	opt, err := goredis.ParseURL(cfg.RedisURL)
	if err != nil {
		slog.Error("parse redis url", "err", err)
		os.Exit(1)
	}
	rdb := goredis.NewClient(opt)
	defer rdb.Close()

	store := redisstore.NewStore(rdb)

	// Optional core-NATS publisher for live driver-position relay (ADR-006).
	var publisher ports.PositionPublisher
	if cfg.NATSURL != "" {
		nc, err := natsgo.Connect(cfg.NATSURL)
		if err != nil {
			slog.Error("connect nats", "err", err)
			os.Exit(1)
		}
		defer nc.Close()
		publisher = locationnats.NewPublisher(nc)
		slog.Info("driver-position relay enabled", "subject", "location.driver.<id>")
	}

	svc := app.NewLocationService(app.Deps{
		Store:     store,
		Clock:     ports.RealClock{},
		Publisher: publisher,
	})

	health := &redisHealthChecker{rdb: rdb}
	h := locationhttp.NewHandler(svc, health)

	r := chi.NewRouter()
	r.Use(trace.Middleware)
	r.Use(pkgmetrics.Middleware("location"))
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))

	r.Get("/healthz", h.Healthz)
	r.Get("/readyz", h.Readyz)
	r.Get("/metrics", pkgmetrics.Handler())

	// Driver presence (US-023, US-024, US-025)
	r.Post("/v1/drivers/me/online", h.GoOnline)
	r.Post("/v1/drivers/me/location", h.Ping)
	r.Delete("/v1/drivers/me/online", h.GoOffline)

	// Nearby query — called by matching service (US-027, US-028, US-029)
	r.Get("/v1/drivers/nearby", h.NearbyDrivers)

	srv := &http.Server{
		Addr:         cfg.Addr,
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		slog.Info("location-service listening", "addr", cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "err", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	slog.Info("shutting down")

	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
}

type redisHealthChecker struct{ rdb *goredis.Client }

func (c *redisHealthChecker) Ready(ctx context.Context) error {
	if err := c.rdb.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("redis: %w", err)
	}
	return nil
}

func healthcheck() {
	resp, err := http.Get("http://localhost:8080/readyz")
	if err != nil || resp.StatusCode != http.StatusOK {
		os.Exit(1)
	}
	os.Exit(0)
}
