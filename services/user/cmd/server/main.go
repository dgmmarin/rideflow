// User service — composition root.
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
	natspkg "github.com/nats-io/nats.go"

	pkgevents "rideflow.io/pkg/events"
	pkgmetrics "rideflow.io/pkg/metrics"
	"rideflow.io/pkg/trace"
	userhttp "rideflow.io/user/internal/adapters/http"
	"rideflow.io/user/internal/adapters/postgres"
	"rideflow.io/user/internal/app"
	"rideflow.io/user/internal/migrate"
	"rideflow.io/user/internal/ports"
)

type config struct {
	Addr        string `envconfig:"ADDR"         default:":8080"`
	DatabaseURL string `envconfig:"DATABASE_URL" required:"true"`
	NATSURL     string `envconfig:"NATS_URL"     default:"nats://nats:4222"`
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

	nc, err := natspkg.Connect(cfg.NATSURL)
	if err != nil {
		slog.Warn("nats connect failed, events disabled", "err", err)
		nc = nil
	} else {
		defer nc.Close()
	}

	var eventPub ports.EventPublisher
	if nc != nil {
		js, err := nc.JetStream()
		if err != nil {
			slog.Warn("jetstream context failed, events disabled", "err", err)
		} else {
			if err := pkgevents.EnsureStream(js, pkgevents.UserStream, []string{"user.>"}); err != nil {
				slog.Warn("ensure user stream failed", "err", err)
			} else {
				eventPub = pkgevents.NewPublisher(js)
			}
		}
	}

	svc := app.NewUserService(app.Deps{
		Profiles:  postgres.NewProfileRepo(pool),
		Drivers:   postgres.NewDriverRepo(pool),
		Documents: postgres.NewDocumentRepo(pool),
		Events:    eventPub,
		IDs:       ports.UUIDv7Gen{},
		Clock:     ports.RealClock{},
	})

	health := &dbHealthChecker{pool: pool}
	h := userhttp.NewHandler(svc, health)

	r := chi.NewRouter()
	r.Use(trace.Middleware)
	r.Use(pkgmetrics.Middleware("user"))
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))

	r.Get("/metrics", pkgmetrics.Handler())
	r.Get("/healthz", h.Healthz)
	r.Get("/readyz", h.Readyz)

	// Profile routes
	r.Get("/v1/me", h.GetMyProfile)
	r.Patch("/v1/me", h.UpdateMyProfile)
	r.Post("/v1/me/driver", h.RegisterAsDriver)

	// Driver public profile
	r.Get("/v1/drivers/{id}", h.GetDriverPublicProfile)

	// Vehicle routes
	r.Post("/v1/vehicles", h.AddVehicle)
	r.Put("/v1/vehicles/{id}", h.UpdateVehicle)

	// Document management (US-039–040)
	r.Post("/v1/me/documents", h.UploadDocument)
	r.Post("/v1/admin/documents/{id}/review", h.ReviewDocument)

	srv := &http.Server{
		Addr:         cfg.Addr,
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		slog.Info("user-service listening", "addr", cfg.Addr)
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
