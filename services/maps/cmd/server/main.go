// Maps service — composition root.
//
// Provider selection is config-only via MAPS_PROVIDER (default "local", a
// keyless deterministic backend). "google" is reserved for the production
// Google Maps Platform adapter and falls back to local until a key is wired.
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

	mapshttp "rideflow.io/maps/internal/adapters/http"
	"rideflow.io/maps/internal/adapters/local"
	"rideflow.io/maps/internal/ports"
	pkgmetrics "rideflow.io/pkg/metrics"
	"rideflow.io/pkg/trace"
)

type config struct {
	Addr     string `envconfig:"ADDR"          default:":8080"`
	Provider string `envconfig:"MAPS_PROVIDER" default:"local"`
	APIKey   string `envconfig:"MAPS_API_KEY"  default:""`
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

	var provider ports.Provider = local.New()
	if cfg.Provider == "google" {
		// TODO: wire the Google Maps Platform adapter once a key is provisioned.
		if cfg.APIKey == "" {
			slog.Warn("MAPS_PROVIDER=google but MAPS_API_KEY unset; using local provider")
		} else {
			slog.Warn("google maps adapter not yet implemented; using local provider")
		}
	}

	h := mapshttp.NewHandler(provider)

	r := chi.NewRouter()
	r.Use(trace.Middleware)
	r.Use(pkgmetrics.Middleware("maps"))
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))

	r.Get("/healthz", h.Healthz)
	r.Get("/readyz", h.Readyz)
	r.Get("/metrics", pkgmetrics.Handler())

	r.Get("/v1/maps/route", h.Route)
	r.Get("/v1/maps/autocomplete", h.Autocomplete)
	r.Get("/v1/maps/place/{place_id}", h.Place)
	r.Get("/v1/maps/geocode", h.Geocode)

	srv := &http.Server{
		Addr:         cfg.Addr,
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		slog.Info("maps-service listening", "addr", cfg.Addr, "provider", cfg.Provider)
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
