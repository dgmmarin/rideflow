// API gateway — single edge for all client traffic.
// Routes REST requests to backend services and verifies JWTs on protected paths.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/golang-jwt/jwt/v5"
	"github.com/kelseyhightower/envconfig"
	"rideflow.io/api-gateway/internal/gateway"
	pkgmetrics "rideflow.io/pkg/metrics"
)

type config struct {
	Addr             string `envconfig:"ADDR"              default:":8080"`
	JWTSigningKey    string `envconfig:"JWT_SIGNING_KEY"   required:"true"`
	AuthAddr         string `envconfig:"AUTH_ADDR"         default:"auth:8080"`
	UserAddr         string `envconfig:"USER_ADDR"         default:"user:8080"`
	TripAddr         string `envconfig:"TRIP_ADDR"         default:"trip:8080"`
	MatchingAddr     string `envconfig:"MATCHING_ADDR"     default:"matching:8080"`
	PricingAddr      string `envconfig:"PRICING_ADDR"      default:"pricing:8080"`
	MapsAddr         string `envconfig:"MAPS_ADDR"         default:"maps:8080"`
	PaymentAddr      string `envconfig:"PAYMENT_ADDR"      default:"payment:8080"`
	LocationAddr     string `envconfig:"LOCATION_ADDR"     default:"location:8080"`
	RatingAddr       string `envconfig:"RATING_ADDR"       default:"rating:8080"`
	NotificationAddr string `envconfig:"NOTIFICATION_ADDR" default:"notification:8080"`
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

	authProxy, err := gateway.NewServiceProxy("http://" + cfg.AuthAddr)
	if err != nil {
		slog.Error("auth proxy", "err", err)
		os.Exit(1)
	}
	userProxy, err := gateway.NewServiceProxy("http://" + cfg.UserAddr)
	if err != nil {
		slog.Error("user proxy", "err", err)
		os.Exit(1)
	}
	tripProxy, err := gateway.NewServiceProxy("http://" + cfg.TripAddr)
	if err != nil {
		slog.Error("trip proxy", "err", err)
		os.Exit(1)
	}
	matchingProxy, err := gateway.NewServiceProxy("http://" + cfg.MatchingAddr)
	if err != nil {
		slog.Error("matching proxy", "err", err)
		os.Exit(1)
	}
	pricingProxy, err := gateway.NewServiceProxy("http://" + cfg.PricingAddr)
	if err != nil {
		slog.Error("pricing proxy", "err", err)
		os.Exit(1)
	}
	mapsProxy, err := gateway.NewServiceProxy("http://" + cfg.MapsAddr)
	if err != nil {
		slog.Error("maps proxy", "err", err)
		os.Exit(1)
	}
	paymentProxy, err := gateway.NewServiceProxy("http://" + cfg.PaymentAddr)
	if err != nil {
		slog.Error("payment proxy", "err", err)
		os.Exit(1)
	}
	locationProxy, err := gateway.NewServiceProxy("http://" + cfg.LocationAddr)
	if err != nil {
		slog.Error("location proxy", "err", err)
		os.Exit(1)
	}
	ratingProxy, err := gateway.NewServiceProxy("http://" + cfg.RatingAddr)
	if err != nil {
		slog.Error("rating proxy", "err", err)
		os.Exit(1)
	}
	notifProxy, err := gateway.NewServiceProxy("http://" + cfg.NotificationAddr)
	if err != nil {
		slog.Error("notification proxy", "err", err)
		os.Exit(1)
	}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP) //nolint:staticcheck
	r.Use(pkgmetrics.Middleware("api-gateway"))
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(streamAwareTimeout(30 * time.Second))

	r.Get("/healthz", healthz)
	r.Get("/readyz", func(w http.ResponseWriter, req *http.Request) {
		readyz(w, req, cfg)
	})
	r.Get("/metrics", pkgmetrics.Handler())

	// Public auth routes — no JWT required.
	r.Route("/v1/auth", func(r chi.Router) {
		r.Mount("/", authProxy)
	})

	// Admin routes — JWT required AND role must be "admin".
	r.Group(func(r chi.Router) {
		r.Use(jwtMiddleware(cfg.JWTSigningKey))
		r.Use(requireRole("admin"))
		r.Post("/v1/admin/documents/{id}/review", userProxy.ServeHTTP)
	})

	// Protected routes — verify JWT, inject X-User-ID + X-User-Role headers.
	r.Group(func(r chi.Router) {
		r.Use(jwtMiddleware(cfg.JWTSigningKey))
		// Notification device token registration.
		r.Post("/v1/me/device-tokens", notifProxy.ServeHTTP)
		// Payment methods under /v1/me — payment service takes precedence over user service.
		r.Route("/v1/me/payment-methods", func(r chi.Router) {
			r.Mount("/", paymentProxy)
		})
		r.Mount("/v1/me", userProxy)
		r.Mount("/v1/vehicles", userProxy)

		// Driver location endpoints (location service) overlap with /v1/drivers (user service).
		r.Post("/v1/drivers/me/online", locationProxy.ServeHTTP)
		r.Post("/v1/drivers/me/location", locationProxy.ServeHTTP)
		r.Delete("/v1/drivers/me/online", locationProxy.ServeHTTP)
		r.Get("/v1/drivers/nearby", locationProxy.ServeHTTP)
		// Driver ride-offer SSE stream (matching service) — long-lived.
		r.Get("/v1/drivers/me/stream", matchingProxy.ServeHTTP)
		// All other /v1/drivers/* routes → user service.
		r.Mount("/v1/drivers", userProxy)

		// Pricing.
		r.Mount("/v1/quotes", pricingProxy)

		// Maps: geocoding, autocomplete, route metrics (user-facing search).
		r.Mount("/v1/maps", mapsProxy)

		// Rating endpoints.
		r.Post("/v1/trips/{id}/ratings", ratingProxy.ServeHTTP)
		r.Get("/v1/users/{id}/reputation", ratingProxy.ServeHTTP)

		// Matching: accept/decline are served by matching service.
		r.Post("/v1/trips/{id}/accept", matchingProxy.ServeHTTP)
		r.Post("/v1/trips/{id}/decline", matchingProxy.ServeHTTP)
		// SSE stream — skip timeout middleware (long-lived connection).
		r.Get("/v1/trips/{id}/stream", tripProxy.ServeHTTP)
		// Ledger for a trip — served by payment service.
		r.Get("/v1/trips/{id}/ledger", paymentProxy.ServeHTTP)
		// All other /v1/trips/* go to the trip service.
		r.Mount("/v1/trips", tripProxy)
	})

	srv := &http.Server{
		Addr:         cfg.Addr,
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		slog.Info("api-gateway listening", "addr", cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "err", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	slog.Info("shutting down")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// streamAwareTimeout applies a request timeout to normal routes but exempts
// long-lived SSE streams (paths ending in /stream): it skips the timeout and
// clears the connection's write deadline so the server's WriteTimeout doesn't
// cut the stream mid-flight. Relies on Unwrap() through the writer wrappers.
func streamAwareTimeout(d time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		timed := middleware.Timeout(d)(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/stream") {
				_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
				next.ServeHTTP(w, r)
				return
			}
			timed.ServeHTTP(w, r)
		})
	}
}

func readyz(w http.ResponseWriter, r *http.Request, cfg config) {
	// For now, gateway is ready if it can bind. Full dep checks TBD.
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// jwtMiddleware validates Bearer tokens on protected routes.
func jwtMiddleware(signingKey string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if len(authHeader) < 8 || authHeader[:7] != "Bearer " {
				writeJSON(w, http.StatusUnauthorized, map[string]any{
					"error": map[string]string{"message": "missing or invalid Authorization header"},
				})
				return
			}
			tokenStr := authHeader[7:]
			tok, err := jwt.Parse(tokenStr, func(t *jwt.Token) (any, error) {
				if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
					return nil, fmt.Errorf("unexpected alg: %v", t.Header["alg"])
				}
				return []byte(signingKey), nil
			})
			if err != nil || !tok.Valid {
				writeJSON(w, http.StatusUnauthorized, map[string]any{
					"error": map[string]string{"message": "invalid token"},
				})
				return
			}
			claims, _ := tok.Claims.(jwt.MapClaims)
			r.Header.Set("X-User-ID", fmt.Sprint(claims["sub"]))
			r.Header.Set("X-User-Role", fmt.Sprint(claims["role"]))
			next.ServeHTTP(w, r)
		})
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// requireRole returns a middleware that rejects requests whose X-User-Role
// header does not match the required role (set by jwtMiddleware).
func requireRole(role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-User-Role") != role {
				writeJSON(w, http.StatusForbidden, map[string]any{
					"error": map[string]string{"message": "insufficient permissions"},
				})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func healthcheck() {
	resp, err := http.Get("http://localhost:8080/readyz")
	if err != nil || resp.StatusCode != http.StatusOK {
		os.Exit(1)
	}
	os.Exit(0)
}
