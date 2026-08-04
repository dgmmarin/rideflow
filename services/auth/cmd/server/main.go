// Auth service — composition root. Wires ports → adapters → app → HTTP.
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

	"rideflow.io/auth/internal/adapters/events"
	authhttp "rideflow.io/auth/internal/adapters/http"
	"rideflow.io/auth/internal/adapters/postgres"
	"rideflow.io/auth/internal/adapters/sms"
	"rideflow.io/auth/internal/adapters/token"
	"rideflow.io/auth/internal/app"
	"rideflow.io/auth/internal/migrate"
	"rideflow.io/auth/internal/ports"
	"rideflow.io/pkg/idempotency"
	pkgmetrics "rideflow.io/pkg/metrics"
	"rideflow.io/pkg/trace"
)

type config struct {
	Addr          string `envconfig:"ADDR" default:":8080"`
	DatabaseURL   string `envconfig:"DATABASE_URL" required:"true"`
	NATSUrl       string `envconfig:"NATS_URL" default:"nats://localhost:4222"`
	JWTSigningKey string `envconfig:"JWT_SIGNING_KEY" required:"true"`
}

func main() {
	// Health-check mode: probe /readyz and exit.
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		healthcheck()
		return
	}

	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})))

	var cfg config
	if err := envconfig.Process("", &cfg); err != nil {
		slog.Error("config error", "err", err)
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

	// NATS publisher (optional; if NATS is down events are silently dropped).
	// Stored as interface so a nil pointer does not masquerade as a non-nil interface.
	var publisher ports.EventPublisher
	if p, err := events.NewNATSPublisher(cfg.NATSUrl); err != nil {
		slog.Warn("NATS unavailable, events disabled", "err", err)
	} else {
		publisher = p
		defer p.Close()
	}

	ids := ports.UUIDv7Gen{}
	clock := ports.RealClock{}

	svc := app.NewAuthService(app.Deps{
		Challenges:  postgres.NewChallengeRepo(pool),
		Sessions:    postgres.NewSessionRepo(pool),
		Users:       postgres.NewUserRepo(pool, ids, clock),
		Tokens:      token.New(cfg.JWTSigningKey),
		SMS:         sms.NewLogProvider(),
		Events:      publisher,
		RateLimiter: postgres.NewOTPRateLimiter(pool),
		Clock:       clock,
		IDs:         ids,
		CodeGen:     ports.RandCodeGen{},
	})

	health := &dbHealthChecker{pool: pool}
	h := authhttp.NewHandler(svc, health)

	idemStore := postgres.NewIdempotencyStore(pool)

	r := chi.NewRouter()
	r.Use(middleware.RealIP)
	r.Use(trace.Middleware) // US-003: inject/propagate X-Request-ID
	r.Use(pkgmetrics.Middleware("auth"))
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))

	r.Get("/healthz", h.Healthz)
	r.Get("/readyz", h.Readyz)
	r.Get("/metrics", pkgmetrics.Handler())

	// Auth routes — OTP endpoints get idempotency (US-005).
	r.With(idempotency.Middleware(idemStore)).Post("/v1/auth/otp", h.RequestOTP)
	r.With(idempotency.Middleware(idemStore)).Post("/v1/auth/verify", h.VerifyOTP)
	r.Post("/v1/auth/refresh", h.RefreshToken)
	r.Post("/v1/auth/logout", h.Logout)

	srv := &http.Server{
		Addr:         cfg.Addr,
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		slog.Info("auth-service listening", "addr", cfg.Addr)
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

// dbHealthChecker implements authhttp.HealthChecker by pinging Postgres.
type dbHealthChecker struct{ pool *pgxpool.Pool }

func (c *dbHealthChecker) Ready(ctx context.Context) error {
	if err := c.pool.Ping(ctx); err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	return nil
}

// healthcheck probes the local /readyz endpoint and exits accordingly.
func healthcheck() {
	resp, err := http.Get("http://localhost:8080/readyz")
	if err != nil || resp.StatusCode != http.StatusOK {
		os.Exit(1)
	}
	os.Exit(0)
}
