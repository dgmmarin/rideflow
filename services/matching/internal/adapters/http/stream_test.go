package http_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	natsserver "github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"

	matchinghttp "rideflow.io/matching/internal/adapters/http"
)

// streamRecorder is a concurrency-safe ResponseWriter implementing http.Flusher
// (the SSE handler writes from a NATS callback goroutine).
type streamRecorder struct {
	mu   sync.Mutex
	hdr  http.Header
	body strings.Builder
}

func newStreamRecorder() *streamRecorder      { return &streamRecorder{hdr: make(http.Header)} }
func (s *streamRecorder) Header() http.Header { return s.hdr }
func (s *streamRecorder) WriteHeader(int)     {}
func (s *streamRecorder) Flush()              {}
func (s *streamRecorder) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.body.Write(p)
}
func (s *streamRecorder) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.body.String()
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

func TestOfferStream_ForwardsOfferToDriver(t *testing.T) {
	nc, err := nats.Connect(startNATS(t))
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()

	h := matchinghttp.NewOfferStreamHandler(nc)
	rec := newStreamRecorder()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/v1/drivers/me/stream", nil).WithContext(ctx)
	req.Header.Set("X-User-ID", "drv-1")

	done := make(chan struct{})
	go func() { h.Stream(rec, req); close(done) }()

	// Publish until the forwarded frame appears (covers the subscribe race).
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		_ = nc.Publish("driver.offer.drv-1",
			[]byte(`{"type":"offer","data":{"trip_id":"t1","product_type":"economy"}}`))
		_ = nc.Flush()
		if strings.Contains(rec.String(), `"type":"offer"`) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done

	out := rec.String()
	if !strings.Contains(out, `"type":"offer"`) {
		t.Fatalf("expected offer frame, got:\n%s", out)
	}
	if !strings.Contains(out, "t1") {
		t.Errorf("expected trip id in forwarded frame:\n%s", out)
	}
}

func TestOfferStream_TagsFramesWithResumableEventIDs(t *testing.T) {
	nc, err := nats.Connect(startNATS(t))
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()

	h := matchinghttp.NewOfferStreamHandler(nc)
	rec := newStreamRecorder()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// Reconnect: client echoes the last id it saw, so the first forwarded
	// frame continues the sequence at 4.
	req := httptest.NewRequest(http.MethodGet, "/v1/drivers/me/stream", nil).WithContext(ctx)
	req.Header.Set("X-User-ID", "drv-1")
	req.Header.Set("Last-Event-ID", "3")

	done := make(chan struct{})
	go func() { h.Stream(rec, req); close(done) }()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		_ = nc.Publish("driver.offer.drv-1",
			[]byte(`{"type":"offer","data":{"trip_id":"t1"}}`))
		_ = nc.Flush()
		if strings.Contains(rec.String(), "id: 4\n") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done

	if out := rec.String(); !strings.Contains(out, "id: 4\n") {
		t.Fatalf("expected forwarded frame at resumed id 4, got:\n%s", out)
	}
}

func TestOfferStream_ReplaysPendingOfferOnConnect(t *testing.T) {
	nc, err := nats.Connect(startNATS(t))
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()

	// Pending replay returns a canned offer envelope for this driver.
	replay := func(_ context.Context, driverID string) ([]byte, error) {
		if driverID != "drv-1" {
			return nil, nil
		}
		return []byte(`{"type":"offer","data":{"trip_id":"t-pending"}}`), nil
	}
	h := matchinghttp.NewOfferStreamHandler(nc).WithPendingReplay(replay)

	rec := newStreamRecorder()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/v1/drivers/me/stream", nil).WithContext(ctx)
	req.Header.Set("X-User-ID", "drv-1")

	done := make(chan struct{})
	go func() { h.Stream(rec, req); close(done) }()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(rec.String(), "t-pending") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done

	out := rec.String()
	if !strings.Contains(out, `"type":"offer"`) || !strings.Contains(out, "t-pending") {
		t.Fatalf("expected replayed pending offer on connect, got:\n%s", out)
	}
}

func TestOfferStream_RequiresDriverID(t *testing.T) {
	nc, err := nats.Connect(startNATS(t))
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()

	h := matchinghttp.NewOfferStreamHandler(nc)
	rec := newStreamRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/drivers/me/stream", nil)

	h.Stream(rec, req)

	if !strings.Contains(rec.String(), "missing X-User-ID") {
		t.Errorf("expected 401 body, got: %s", rec.String())
	}
}
