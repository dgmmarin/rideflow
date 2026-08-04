package http

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"rideflow.io/pkg/metrics"
)

// PendingReplay returns the SSE bytes of the offer currently outstanding to a
// driver (already an `{"type":"offer",...}` envelope), or nil if none. Used to
// re-deliver a still-open offer when a driver's stream reconnects (Phase 5).
type PendingReplay func(ctx context.Context, driverID string) ([]byte, error)

// OfferStreamHandler serves SSE ride-offer streams to drivers (Phase 4a).
// It forwards core-NATS messages on driver.offer.<driverID> verbatim — each is
// already a full SSE envelope ({"type":"offer",...}) produced by OfferPublisher.
type OfferStreamHandler struct {
	nc      *nats.Conn
	pending PendingReplay // optional; nil disables reconnect replay
}

func NewOfferStreamHandler(nc *nats.Conn) *OfferStreamHandler {
	return &OfferStreamHandler{nc: nc}
}

// WithPendingReplay enables re-delivering a still-open offer on (re)connect.
func (h *OfferStreamHandler) WithPendingReplay(p PendingReplay) *OfferStreamHandler {
	h.pending = p
	return h
}

// Stream handles GET /v1/drivers/me/stream.
func (h *OfferStreamHandler) Stream(w http.ResponseWriter, r *http.Request) {
	driverID := r.Header.Get("X-User-ID")
	if driverID == "" {
		writeError(w, http.StatusUnauthorized, "missing X-User-ID")
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming not supported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	flusher.Flush() // open the stream immediately

	// Long-lived stream: clear the server's WriteTimeout for this connection.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})

	metrics.StreamOpened("matching", "offer")
	defer metrics.StreamClosed("matching", "offer")

	// Resume support (Phase 5): tag each frame with a monotonic `id:` and
	// continue the sequence from Last-Event-ID across reconnects.
	var seq int64
	if lid := r.Header.Get("Last-Event-ID"); lid != "" {
		if n, perr := strconv.ParseInt(lid, 10, 64); perr == nil && n >= 0 {
			seq = n + 1
		}
	}

	// send serializes writes (the NATS callback runs on its own goroutine) and
	// tags each frame with the running id.
	var mu sync.Mutex
	send := func(data []byte) {
		mu.Lock()
		fmt.Fprintf(w, "id: %d\ndata: %s\n\n", seq, data)
		seq++
		flusher.Flush()
		mu.Unlock()
		metrics.Frame("matching", "offer")
	}

	sub, err := h.nc.Subscribe("driver.offer."+driverID, func(msg *nats.Msg) {
		send(msg.Data)
	})
	if err != nil {
		return
	}
	defer func() { _ = sub.Unsubscribe() }()

	// Reconnect replay (Phase 5): after subscribing (so a concurrently-published
	// offer is never missed), re-deliver any still-open offer for this driver. A
	// rare duplicate with a live frame is harmless — the driver app ignores an
	// offer it's already showing.
	if h.pending != nil {
		if data, perr := h.pending(r.Context(), driverID); perr == nil && data != nil {
			send(data)
		}
	}

	<-r.Context().Done()
}
