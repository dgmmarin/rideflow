// Pricing service — composition root.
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
	goredis "github.com/redis/go-redis/v9"

	pkgmetrics "rideflow.io/pkg/metrics"
	"rideflow.io/pkg/trace"
	pricinghttp "rideflow.io/pricing/internal/adapters/http"
	"rideflow.io/pricing/internal/adapters/location"
	"rideflow.io/pricing/internal/adapters/maps"
	pricingredis "rideflow.io/pricing/internal/adapters/redis"
	"rideflow.io/pricing/internal/app"
	"rideflow.io/pricing/internal/ports"
)

type config struct {
	Addr         string `envconfig:"ADDR"         default:":8080"`
	RedisURL     string `envconfig:"REDIS_URL"    required:"true"`
	MapsURL      string `envconfig:"MAPS_URL"     required:"true"`
	LocationAddr string `envconfig:"LOCATION_ADDR" default:"location:8080"`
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

	svc := app.NewPricingService(app.Deps{
		Quotes: pricingredis.NewQuoteRepo(rdb),
		Maps:   maps.NewClient(cfg.MapsURL),
		Demand: location.NewClient("http://" + cfg.LocationAddr),
		IDs:    ports.UUIDv7Gen{},
		Clock:  ports.RealClock{},
	})

	health := &redisHealthChecker{rdb: rdb}
	h := pricinghttp.NewHandler(svc, health)

	r := chi.NewRouter()
	r.Use(trace.Middleware)
	r.Use(pkgmetrics.Middleware("pricing"))
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))

	r.Get("/healthz", h.Healthz)
	r.Get("/readyz", h.Readyz)
	r.Get("/metrics", pkgmetrics.Handler())

	r.Post("/v1/quotes", h.CreateQuote)
	r.Get("/v1/quotes/{id}", h.GetQuote)
	r.Post("/v1/internal/quotes/{id}/final-fare", h.FinalFare)

	srv := &http.Server{
		Addr:         cfg.Addr,
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		slog.Info("pricing-service listening", "addr", cfg.Addr)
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
