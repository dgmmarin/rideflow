// Matching service — composition root.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/kelseyhightower/envconfig"
	"github.com/nats-io/nats.go"
	goredis "github.com/redis/go-redis/v9"

	matchinghttp "rideflow.io/matching/internal/adapters/http"
	"rideflow.io/matching/internal/adapters/location"
	natsconsumer "rideflow.io/matching/internal/adapters/nats"
	ratingclient "rideflow.io/matching/internal/adapters/rating"
	redistore "rideflow.io/matching/internal/adapters/redis"
	"rideflow.io/matching/internal/adapters/trips"
	"rideflow.io/matching/internal/app"
	"rideflow.io/matching/internal/ports"
	pkgevents "rideflow.io/pkg/events"
	pkgmetrics "rideflow.io/pkg/metrics"
	"rideflow.io/pkg/trace"
)

type config struct {
	Addr         string `envconfig:"ADDR"          default:":8080"`
	RedisURL     string `envconfig:"REDIS_URL"     required:"true"`
	NATSURL      string `envconfig:"NATS_URL"      required:"true"`
	TripAddr     string `envconfig:"TRIP_ADDR"     required:"true"`
	LocationAddr string `envconfig:"LOCATION_ADDR" required:"true"`
	RatingAddr   string `envconfig:"RATING_ADDR"   default:"rating:8080"`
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

	offerStore := redistore.NewOfferStore(rdb)
	svc := app.NewMatchingService(app.Deps{
		Offers:    offerStore,
		Trips:     trips.NewClient("http://" + cfg.TripAddr),
		Location:  location.NewClient("http://" + cfg.LocationAddr),
		Rating:    ratingclient.NewClient("http://" + cfg.RatingAddr),
		Publisher: natsconsumer.NewOfferPublisher(nc),
		IDs:       ports.UUIDv7Gen{},
		Clock:     ports.RealClock{},
	})

	sub, err := natsconsumer.Subscribe(js, svc)
	if err != nil {
		slog.Error("nats subscribe", "err", err)
		os.Exit(1)
	}
	defer func() { _ = sub.Unsubscribe() }()

	h := matchinghttp.NewHandler(svc)
	// Replay a still-open offer when a driver's SSE stream reconnects (Phase 5).
	replay := func(ctx context.Context, driverID string) ([]byte, error) {
		n, err := offerStore.GetPending(ctx, driverID)
		if err != nil || n == nil {
			return nil, err
		}
		return natsconsumer.EncodeOfferEnvelope(*n)
	}
	offerStream := matchinghttp.NewOfferStreamHandler(nc).WithPendingReplay(replay)

	r := chi.NewRouter()
	r.Use(trace.Middleware)
	r.Use(pkgmetrics.Middleware("matching"))
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Get("/metrics", pkgmetrics.Handler())
	r.Get("/healthz", h.Healthz)
	r.Get("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	// Long-lived SSE — registered without the 30s request timeout (Phase 4a).
	r.Get("/v1/drivers/me/stream", offerStream.Stream)

	// Request/response routes carry the 30s timeout.
	r.Group(func(r chi.Router) {
		r.Use(middleware.Timeout(30 * time.Second))
		r.Post("/v1/trips/{id}/accept", h.Accept)
		r.Post("/v1/trips/{id}/decline", h.Decline)
	})

	srv := &http.Server{
		Addr:         cfg.Addr,
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		slog.Info("matching-service listening", "addr", cfg.Addr)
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

func healthcheck() {
	resp, err := http.Get("http://localhost:8080/readyz")
	if err != nil || resp.StatusCode != http.StatusOK {
		os.Exit(1)
	}
	os.Exit(0)
}
