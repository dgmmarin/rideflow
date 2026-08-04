// Package metrics provides RED (Rate, Errors, Duration) instrumentation for
// HTTP handlers and event consumers.
package metrics

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	httpRequests = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total",
		Help: "Total HTTP requests by service, route, method and status.",
	}, []string{"service", "route", "method", "status"})

	httpDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "HTTP request latency by service, route and method.",
		Buckets: prometheus.DefBuckets,
	}, []string{"service", "route", "method"})

	eventProcessed = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "event_processed_total",
		Help: "Total events processed by service, subject and result (ok|error).",
	}, []string{"service", "subject", "result"})

	eventDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "event_processing_duration_seconds",
		Help:    "Event handler latency by service and subject.",
		Buckets: prometheus.DefBuckets,
	}, []string{"service", "subject"})

	// Real-time (SSE) instrumentation. Long-lived SSE connections aren't well
	// captured by the request-duration histogram, so they get their own signals.
	sseActiveStreams = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "sse_active_streams",
		Help: "Currently open SSE streams by service and stream type.",
	}, []string{"service", "stream"})

	realtimeFrames = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "realtime_frames_total",
		Help: "SSE frames pushed to clients by service and kind (e.g. driver_location, eta, offer).",
	}, []string{"service", "kind"})

	offerEvents = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "matching_offer_events_total",
		Help: "Matching offer lifecycle events (published, accepted, declined, expired, no_drivers).",
	}, []string{"event"})
)

// StreamOpened increments the active-SSE-streams gauge for a (service, stream).
// Pair every call with StreamClosed (defer) when the connection ends.
func StreamOpened(service, stream string) {
	sseActiveStreams.WithLabelValues(service, stream).Inc()
}

// StreamClosed decrements the active-SSE-streams gauge for a (service, stream).
func StreamClosed(service, stream string) {
	sseActiveStreams.WithLabelValues(service, stream).Dec()
}

// Frame records one SSE frame pushed to a client (e.g. "driver_location", "eta").
func Frame(service, kind string) {
	realtimeFrames.WithLabelValues(service, kind).Inc()
}

// OfferEvent records a matching offer lifecycle event (e.g. "published", "accepted").
func OfferEvent(event string) {
	offerEvents.WithLabelValues(event).Inc()
}

// Middleware returns a chi-compatible middleware that records RED metrics for
// every HTTP request. serviceName should be the owning service (e.g. "trip").
func Middleware(serviceName string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := newStatusRecorder(w)
			next.ServeHTTP(ww, r)

			route := chi.RouteContext(r.Context()).RoutePattern()
			if route == "" {
				route = r.URL.Path
			}
			status := strconv.Itoa(ww.status)
			elapsed := time.Since(start).Seconds()

			httpRequests.WithLabelValues(serviceName, route, r.Method, status).Inc()
			// Long-lived SSE streams would pollute the latency histogram with their
			// whole-connection lifetime, so count the request but skip the duration —
			// the sse_active_streams gauge is the right signal for those.
			if !strings.HasPrefix(ww.Header().Get("Content-Type"), "text/event-stream") {
				httpDuration.WithLabelValues(serviceName, route, r.Method).Observe(elapsed)
			}
		})
	}
}

// Handler returns the Prometheus HTTP handler for the /metrics endpoint.
func Handler() http.HandlerFunc {
	h := promhttp.Handler()
	return h.ServeHTTP
}

// InstrumentConsumer wraps an event handler function with RED metrics.
// serviceName is the owning service; subject is the NATS subject.
func InstrumentConsumer(serviceName, subject string, fn func() error) error {
	start := time.Now()
	err := fn()
	elapsed := time.Since(start).Seconds()

	result := "ok"
	if err != nil {
		result = "error"
	}
	eventProcessed.WithLabelValues(serviceName, subject, result).Inc()
	eventDuration.WithLabelValues(serviceName, subject).Observe(elapsed)
	return err
}

// statusRecorder wraps ResponseWriter to capture the status code.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func newStatusRecorder(w http.ResponseWriter) *statusRecorder {
	return &statusRecorder{ResponseWriter: w, status: http.StatusOK}
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Unwrap exposes the wrapped ResponseWriter so http.ResponseController can reach
// the underlying connection (e.g. to clear the write deadline for SSE streams).
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// Flush implements http.Flusher, delegating to the wrapped writer. Without this,
// embedding the http.ResponseWriter interface hides the underlying Flusher, which
// breaks SSE handlers and causes chi's WrapResponseWriter to downgrade to a
// non-flushing writer.
func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
