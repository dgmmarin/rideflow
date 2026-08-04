// Trip service — composition root.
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
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kelseyhightower/envconfig"
	"github.com/nats-io/nats.go"

	pkgevents "rideflow.io/pkg/events"
	pkgidempotency "rideflow.io/pkg/idempotency"
	pkgmetrics "rideflow.io/pkg/metrics"
	"rideflow.io/pkg/trace"
	"rideflow.io/trip/internal/adapters/events"
	triphttp "rideflow.io/trip/internal/adapters/http"
	"rideflow.io/trip/internal/adapters/maps"
	"rideflow.io/trip/internal/adapters/postgres"
	"rideflow.io/trip/internal/adapters/pricing"
	"rideflow.io/trip/internal/app"
	"rideflow.io/trip/internal/migrate"
	"rideflow.io/trip/internal/ports"
)

type config struct {
	Addr        string `envconfig:"ADDR"         default:":8080"`
	DatabaseURL string `envconfig:"DATABASE_URL" required:"true"`
	NATSURL     string `envconfig:"NATS_URL"     required:"true"`
	PricingAddr string `envconfig:"PRICING_ADDR" required:"true"`
	MapsURL     string `envconfig:"MAPS_URL"     default:""`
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

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("connect postgres", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := migrate.Run(ctx, pool); err != nil {
		slog.Error("migrations failed", "err", err)
		os.Exit(1)
	}

	nc, err := nats.Connect(cfg.NATSURL)
	if err != nil {
		slog.Error("connect nats", "err", err)
		os.Exit(1)
	}
	defer nc.Close()

	js, err := nc.JetStream()
	if err != nil {
		slog.Error("jetstream context", "err", err)
		os.Exit(1)
	}
	if err := pkgevents.EnsureStream(js, pkgevents.TripStream, []string{"trip.>"}); err != nil {
		slog.Error("ensure trip stream", "err", err)
		os.Exit(1)
	}

	svc := app.NewTripService(app.Deps{
		Trips:   postgres.NewTripRepo(pool),
		Pricing: pricing.NewClient("http://" + cfg.PricingAddr),
		Events:  events.NewPublisher(js),
		IDs:     ports.UUIDv7Gen{},
		Clock:   ports.RealClock{},
	})

	idempotencyStore := postgres.NewIdempotencyStore(pool)
	health := &dbHealthChecker{pool: pool}
	h := triphttp.NewHandler(svc, health)

	// Optional maps client for ETA recompute on the SSE stream (Phase 3b).
	var routeClient triphttp.RouteClient
	if cfg.MapsURL != "" {
		routeClient = maps.NewClient(cfg.MapsURL)
	}
	stream := triphttp.NewStreamHandler(svc, nc, routeClient) // core NATS subscribe for SSE — receives JS-published messages

	r := chi.NewRouter()
	r.Use(trace.Middleware)
	r.Use(pkgmetrics.Middleware("trip"))
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))

	r.Get("/metrics", pkgmetrics.Handler())
	r.Get("/healthz", h.Healthz)
	r.Get("/readyz", h.Readyz)

	r.With(pkgidempotency.Middleware(idempotencyStore)).Post("/v1/trips", h.CreateTrip)
	r.Get("/v1/trips/{id}", h.GetTrip)
	r.Post("/v1/trips/{id}/arrive", h.Arrive)
	r.Post("/v1/trips/{id}/start", h.Start)
	r.Post("/v1/trips/{id}/complete", h.Complete)
	r.Post("/v1/trips/{id}/cancel", h.Cancel)
	r.Get("/v1/trips/{id}/events", h.Events)
	r.Get("/v1/trips/{id}/stream", stream.Stream)

	// Internal system routes — called by matching service, not exposed through gateway.
	r.Post("/v1/internal/trips/{id}/matching", h.Matching)
	r.Post("/v1/internal/trips/{id}/match", h.Match)
	r.Post("/v1/internal/trips/{id}/no-drivers", h.NoDrivers)

	srv := &http.Server{
		Addr:         cfg.Addr,
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		slog.Info("trip-service listening", "addr", cfg.Addr)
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

type dbHealthChecker struct{ pool *pgxpool.Pool }

func (c *dbHealthChecker) Ready(ctx context.Context) error {
	if err := c.pool.Ping(ctx); err != nil {
		return fmt.Errorf("postgres: %w", err)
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
