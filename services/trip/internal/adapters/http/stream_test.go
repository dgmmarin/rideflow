package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	natsserver "github.com/nats-io/nats-server/v2/server"
	"rideflow.io/trip/internal/domain"
)

type fakeGetter struct{ trip *domain.Trip }

func (f fakeGetter) GetTrip(_ context.Context, _, _ string) (*domain.Trip, error) {
	return f.trip, nil
}

// fakeRouteClient returns canned ETA/polyline and counts calls.
type fakeRouteClient struct {
	durationS int64
	polyline  string
	calls     int32
}

func (f *fakeRouteClient) Route(_ context.Context, _, _, _, _ float64) (int64, string, error) {
	atomic.AddInt32(&f.calls, 1)
	return f.durationS, f.polyline, nil
}

// flushRecorder is a concurrency-safe ResponseWriter implementing http.Flusher,
// since the SSE handler writes from multiple NATS callback goroutines.
type flushRecorder struct {
	mu   sync.Mutex
	hdr  http.Header
	body strings.Builder
}

func newFlushRecorder() *flushRecorder { return &flushRecorder{hdr: make(http.Header)} }
func (f *flushRecorder) Header() http.Header { return f.hdr }
func (f *flushRecorder) WriteHeader(int)     {}
func (f *flushRecorder) Flush()              {}
func (f *flushRecorder) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.body.Write(p)
}
func (f *flushRecorder) String() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.body.String()
}

func startNATS(t *testing.T) string {
	t.Helper()
	srv, err := natsserver.NewServer(&natsserver.Options{Port: -1, NoLog: true, NoSigs: true})
	if err != nil {
		t.Fatal(err)
	}
	go srv.Start()
	if !srv.ReadyForConnections(5 * time.Second) {
		t.Fatal("nats not ready")
	}
	t.Cleanup(srv.Shutdown)
	return srv.ClientURL()
}

func TestStream_RelaysDriverLocationForAssignedDriver(t *testing.T) {
	nc, err := nats.Connect(startNATS(t))
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()

	trip := &domain.Trip{
		ID: "trip-1", RiderID: "rider-1", DriverID: "drv-1",
		State: domain.TripStateMatched,
	}
	h := NewStreamHandler(fakeGetter{trip: trip}, nc, nil)

	rec := newFlushRecorder()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/v1/trips/trip-1/stream", nil).WithContext(ctx)
	req.Header.Set("X-User-ID", "rider-1")
	req.SetPathValue("id", "trip-1")

	done := make(chan struct{})
	go func() { h.Stream(rec, req); close(done) }()

	// Publish positions until the relayed frame appears (covers the subscribe race).
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		_ = nc.Publish("location.driver.drv-1", []byte(`{"driver_id":"drv-1","lat":37.78,"lng":-122.41}`))
		_ = nc.Flush()
		if strings.Contains(rec.String(), "driver_location") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done

	out := rec.String()
	if !strings.Contains(out, `"type":"snapshot"`) {
		t.Errorf("missing snapshot frame:\n%s", out)
	}
	if !strings.Contains(out, "driver_location") {
		t.Fatalf("expected driver_location frame, got:\n%s", out)
	}
	if !strings.Contains(out, "37.78") {
		t.Errorf("expected position payload in relayed frame:\n%s", out)
	}
}

func TestStream_SubscribesOnTripMatchedEvent(t *testing.T) {
	nc, err := nats.Connect(startNATS(t))
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()

	// Trip starts MATCHING (no driver yet); assignment arrives as an event.
	trip := &domain.Trip{ID: "trip-2", RiderID: "rider-1", State: domain.TripStateMatching}
	h := NewStreamHandler(fakeGetter{trip: trip}, nc, nil)

	rec := newFlushRecorder()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/v1/trips/trip-2/stream", nil).WithContext(ctx)
	req.Header.Set("X-User-ID", "rider-1")
	req.SetPathValue("id", "trip-2")

	done := make(chan struct{})
	go func() { h.Stream(rec, req); close(done) }()

	// Wait for the trip.> subscription to be live (snapshot written).
	for time.Now().Before(time.Now().Add(time.Second)) {
		if strings.Contains(rec.String(), "snapshot") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	// Announce the match → handler should begin relaying drv-9 positions.
	_ = nc.Publish("trip.TripMatched", []byte(`{"trip_id":"trip-2","driver_id":"drv-9"}`))
	_ = nc.Flush()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		_ = nc.Publish("location.driver.drv-9", []byte(`{"driver_id":"drv-9","lat":40.1,"lng":-74.2}`))
		_ = nc.Flush()
		if strings.Contains(rec.String(), "driver_location") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done

	out := rec.String()
	if !strings.Contains(out, "TripMatched") {
		t.Errorf("missing TripMatched frame:\n%s", out)
	}
	if !strings.Contains(out, "driver_location") || !strings.Contains(out, "40.1") {
		t.Fatalf("expected relayed driver_location after match, got:\n%s", out)
	}
}

func TestStream_EmitsEventIDsAndResumesFromLastEventID(t *testing.T) {
	nc, err := nats.Connect(startNATS(t))
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()

	// Terminal trip → snapshot is sent, then the stream closes immediately, so
	// the output is deterministic (exactly one frame).
	trip := &domain.Trip{ID: "trip-id", RiderID: "rider-1", State: domain.TripStateCompleted}
	h := NewStreamHandler(fakeGetter{trip: trip}, nc, nil)

	// Fresh connection: snapshot gets id 0.
	rec := newFlushRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/trips/trip-id/stream", nil)
	req.Header.Set("X-User-ID", "rider-1")
	req.SetPathValue("id", "trip-id")
	h.Stream(rec, req)
	if out := rec.String(); !strings.Contains(out, "id: 0\n") {
		t.Errorf("fresh stream: expected snapshot at id 0, got:\n%s", out)
	}

	// Reconnect echoing Last-Event-ID: 7 → next id continues at 8.
	rec2 := newFlushRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/v1/trips/trip-id/stream", nil)
	req2.Header.Set("X-User-ID", "rider-1")
	req2.Header.Set("Last-Event-ID", "7")
	req2.SetPathValue("id", "trip-id")
	h.Stream(rec2, req2)
	if out := rec2.String(); !strings.Contains(out, "id: 8\n") {
		t.Errorf("resumed stream: expected snapshot at id 8, got:\n%s", out)
	}
}

func TestStream_EmitsEtaOnDriverPosition(t *testing.T) {
	nc, err := nats.Connect(startNATS(t))
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()

	trip := &domain.Trip{
		ID: "trip-3", RiderID: "rider-1", DriverID: "drv-3",
		State:   domain.TripStateMatched,
		Pickup:  domain.Location{Lat: 37.7749, Lng: -122.4194},
		Dropoff: domain.Location{Lat: 37.8044, Lng: -122.2712},
	}
	route := &fakeRouteClient{durationS: 420, polyline: "abc123"}
	h := NewStreamHandler(fakeGetter{trip: trip}, nc, route)

	rec := newFlushRecorder()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/v1/trips/trip-3/stream", nil).WithContext(ctx)
	req.Header.Set("X-User-ID", "rider-1")
	req.SetPathValue("id", "trip-3")

	done := make(chan struct{})
	go func() { h.Stream(rec, req); close(done) }()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		_ = nc.Publish("location.driver.drv-3", []byte(`{"driver_id":"drv-3","lat":37.78,"lng":-122.41}`))
		_ = nc.Flush()
		if strings.Contains(rec.String(), `"type":"eta"`) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done

	out := rec.String()
	if !strings.Contains(out, `"type":"eta"`) {
		t.Fatalf("expected eta frame, got:\n%s", out)
	}
	if !strings.Contains(out, `"eta_seconds":420`) {
		t.Errorf("expected eta_seconds 420 from route client, got:\n%s", out)
	}
	if !strings.Contains(out, "abc123") {
		t.Errorf("expected polyline in eta frame, got:\n%s", out)
	}
	if atomic.LoadInt32(&route.calls) == 0 {
		t.Error("route client was never called")
	}
}
