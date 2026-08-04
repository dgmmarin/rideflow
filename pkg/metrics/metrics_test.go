package metrics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

// deadlineWriter implements the SetWriteDeadline method http.ResponseController
// looks for, so we can verify the metrics wrapper doesn't hide it.
type deadlineWriter struct {
	http.ResponseWriter
	deadlineCleared bool
}

func (d *deadlineWriter) SetWriteDeadline(t time.Time) error {
	if t.IsZero() {
		d.deadlineCleared = true
	}
	return nil
}

// durationSampleCount returns how many observations the duration histogram holds
// for the given route label (0 if the series was never observed).
func durationSampleCount(t *testing.T, route string) uint64 {
	t.Helper()
	mfs, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}
	var count uint64
	for _, mf := range mfs {
		if mf.GetName() != "http_request_duration_seconds" {
			continue
		}
		for _, m := range mf.GetMetric() {
			for _, l := range m.GetLabel() {
				if l.GetName() == "route" && l.GetValue() == route {
					count += m.GetHistogram().GetSampleCount()
				}
			}
		}
	}
	return count
}

// flushTracker is a ResponseWriter that records whether Flush was called and
// implements http.Flusher (as the real net/http writer does for SSE).
type flushTracker struct {
	http.ResponseWriter
	flushed bool
}

func (f *flushTracker) Flush() { f.flushed = true }

// The RED metrics middleware must not strip http.Flusher from the response
// writer. SSE handlers (e.g. the trip event stream) type-assert the writer to
// http.Flusher; if the wrapper hides it, streaming breaks with "streaming not
// supported" — and chi's downstream WrapResponseWriter further downgrades to a
// non-flushing writer when it sees no Flusher above it.
func TestMiddleware_PreservesFlusher(t *testing.T) {
	tracker := &flushTracker{ResponseWriter: httptest.NewRecorder()}

	var gotFlusher bool
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fl, ok := w.(http.Flusher)
		gotFlusher = ok
		if ok {
			fl.Flush()
		}
	})

	req := httptest.NewRequest(http.MethodGet, "/v1/trips/x/stream", nil)
	// Middleware reads the chi route pattern from context; provide one so it
	// doesn't panic on a bare request.
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, chi.NewRouteContext()))

	Middleware("test")(next).ServeHTTP(tracker, req)

	if !gotFlusher {
		t.Fatal("handler's ResponseWriter must implement http.Flusher (SSE requires it)")
	}
	if !tracker.flushed {
		t.Fatal("Flush must delegate to the underlying ResponseWriter")
	}
}

func TestSSEActiveStreamsGauge_OpenClose(t *testing.T) {
	g := sseActiveStreams.WithLabelValues("trip", "trip-test")

	StreamOpened("trip", "trip-test")
	StreamOpened("trip", "trip-test")
	if v := testutil.ToFloat64(g); v != 2 {
		t.Fatalf("active streams = %v, want 2", v)
	}
	StreamClosed("trip", "trip-test")
	if v := testutil.ToFloat64(g); v != 1 {
		t.Fatalf("active streams after close = %v, want 1", v)
	}
}

func TestRealtimeFrameAndOfferCounters(t *testing.T) {
	frame := realtimeFrames.WithLabelValues("trip", "frame-test")
	Frame("trip", "frame-test")
	Frame("trip", "frame-test")
	if v := testutil.ToFloat64(frame); v != 2 {
		t.Fatalf("frame counter = %v, want 2", v)
	}

	offer := offerEvents.WithLabelValues("published-test")
	OfferEvent("published-test")
	if v := testutil.ToFloat64(offer); v != 1 {
		t.Fatalf("offer counter = %v, want 1", v)
	}
}

func TestMiddleware_AllowsClearingWriteDeadline(t *testing.T) {
	dw := &deadlineWriter{ResponseWriter: httptest.NewRecorder()}

	var ctlErr error
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		ctlErr = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	})
	req := httptest.NewRequest(http.MethodGet, "/v1/trips/x/stream", nil)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, chi.NewRouteContext()))

	Middleware("test")(next).ServeHTTP(dw, req)

	if ctlErr != nil {
		t.Fatalf("SetWriteDeadline through wrapper: %v", ctlErr)
	}
	if !dw.deadlineCleared {
		t.Fatal("write-deadline setter not reached through statusRecorder (missing Unwrap?)")
	}
}

func TestMiddleware_SkipsDurationHistogramForSSE(t *testing.T) {
	sseRoute := "/sse-skip-test"
	normalRoute := "/normal-route-test"

	sse := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
	})
	normal := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	serve := func(h http.Handler, path string) {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, chi.NewRouteContext()))
		Middleware("test")(h).ServeHTTP(httptest.NewRecorder(), req)
	}

	serve(sse, sseRoute)
	serve(normal, normalRoute)

	// The request is still counted (Rate/Errors), but its duration is skipped.
	if v := testutil.ToFloat64(httpRequests.WithLabelValues("test", sseRoute, "GET", "200")); v != 1 {
		t.Fatalf("SSE request counter = %v, want 1", v)
	}
	if c := durationSampleCount(t, sseRoute); c != 0 {
		t.Fatalf("SSE duration samples = %d, want 0 (should be skipped)", c)
	}
	// A normal request's duration IS recorded — proves the skip is conditional.
	if c := durationSampleCount(t, normalRoute); c != 1 {
		t.Fatalf("normal-route duration samples = %d, want 1", c)
	}
}
