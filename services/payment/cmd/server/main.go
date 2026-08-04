// Payment service — composition root.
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
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kelseyhightower/envconfig"
	"github.com/nats-io/nats.go"

	"rideflow.io/payment/internal/adapters/events"
	payhttp "rideflow.io/payment/internal/adapters/http"
	natsconsumer "rideflow.io/payment/internal/adapters/nats"
	"rideflow.io/payment/internal/adapters/postgres"
	"rideflow.io/payment/internal/adapters/psp"
	"rideflow.io/payment/internal/app"
	"rideflow.io/payment/internal/migrate"
	"rideflow.io/payment/internal/ports"
	pkgevents "rideflow.io/pkg/events"
	pkgmetrics "rideflow.io/pkg/metrics"
	"rideflow.io/pkg/trace"
)

type config struct {
	Addr        string `envconfig:"ADDR"         default:":8080"`
	DatabaseURL string `envconfig:"DATABASE_URL" required:"true"`
	NATSURL     string `envconfig:"NATS_URL"     required:"true"`
	PSPURL      string `envconfig:"PSP_URL"      default:"http://psp-stub:8080"`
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

	pool, err := pgxpool.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		slog.Error("pg connect", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := migrate.Run(context.Background(), pool); err != nil {
		slog.Error("migration", "err", err)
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
	if err := pkgevents.EnsureStream(js, pkgevents.PaymentStream, []string{"payment.>"}); err != nil {
		slog.Error("ensure payment stream", "err", err)
		os.Exit(1)
	}

	svc := app.NewPaymentService(app.Deps{
		Methods: postgres.NewMethodRepo(pool),
		Auths:   postgres.NewAuthRepo(pool),
		Ledger:  postgres.NewLedgerRepo(pool),
		PSP:     psp.NewClient(cfg.PSPURL),
		Events:  events.NewPublisher(js),
		IDs:     ports.UUIDv7Gen{},
		Clock:   ports.RealClock{},
	})

	subs, err := natsconsumer.Subscribe(js, svc)
	if err != nil {
		slog.Error("nats subscribe", "err", err)
		os.Exit(1)
	}
	for _, s := range subs {
		defer func(s interface{ Unsubscribe() error }) { _ = s.Unsubscribe() }(s)
	}

	h := payhttp.NewHandler(svc)

	r := chi.NewRouter()
	r.Use(trace.Middleware)
	r.Use(pkgmetrics.Middleware("payment"))
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))

	r.Get("/metrics", pkgmetrics.Handler())
	r.Get("/healthz", h.Healthz)
	r.Get("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	r.Post("/v1/me/payment-methods", h.AddMethod)
	r.Get("/v1/me/payment-methods", h.ListMethods)
	r.Put("/v1/me/payment-methods/{id}/default", h.SetDefault)
	r.Delete("/v1/me/payment-methods/{id}", h.RemoveMethod)
	r.Get("/v1/trips/{id}/ledger", h.GetLedger)

	srv := &http.Server{
		Addr:         cfg.Addr,
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		slog.Info("payment-service listening", "addr", cfg.Addr)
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
