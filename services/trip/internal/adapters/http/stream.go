package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"rideflow.io/pkg/metrics"
	"rideflow.io/trip/internal/domain"
)

// etaThrottle is the minimum interval between ETA recomputations per stream.
const etaThrottle = 5 * time.Second

// TripGetter is the subset of TripSvc needed by the SSE handler.
type TripGetter interface {
	GetTrip(ctx context.Context, tripID, callerID string) (*domain.Trip, error)
}

// RouteClient computes the ETA (seconds) and route geometry for a leg —
// driver→pickup while approaching, driver→dropoff once in progress (ADR-006/3b).
type RouteClient interface {
	Route(ctx context.Context, fromLat, fromLng, toLat, toLng float64) (durationS int64, polyline string, err error)
}

// StreamHandler serves SSE trip-event streams (US-047–050) plus live driver
// position relay (ADR-006) and throttled ETA recompute (Phase 3b).
type StreamHandler struct {
	svc  TripGetter
	nc   *nats.Conn
	maps RouteClient // optional; nil disables ETA frames
}

func NewStreamHandler(svc TripGetter, nc *nats.Conn, maps RouteClient) *StreamHandler {
	return &StreamHandler{svc: svc, nc: nc, maps: maps}
}

// Stream handles GET /v1/trips/{id}/stream — pushes trip events as SSE, and once
// a driver is assigned, relays that driver's live positions as `driver_location`
// frames (subscribed from the core-NATS subject location.driver.<driverID>).
func (h *StreamHandler) Stream(w http.ResponseWriter, r *http.Request) {
	callerID := r.Header.Get("X-User-ID")
	if callerID == "" {
		writeError(w, http.StatusUnauthorized, "missing X-User-ID")
		return
	}
	tripID := r.PathValue("id")

	trip, err := h.svc.GetTrip(r.Context(), tripID, callerID)
	if err != nil {
		if errors.Is(err, domain.ErrTripNotFound) {
			writeError(w, http.StatusNotFound, "trip not found")
			return
		}
		if errors.Is(err, domain.ErrForbidden) {
			writeError(w, http.StatusForbidden, "not a participant")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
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

	// Long-lived stream: clear the server's WriteTimeout for this connection so
	// it isn't cut off mid-stream (best-effort; relies on Unwrap in wrappers).
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})

	metrics.StreamOpened("trip", "trip")
	defer metrics.StreamClosed("trip", "trip")

	// Resume support (Phase 5): every frame carries a monotonic `id:`. On
	// reconnect the client echoes the last id back via Last-Event-ID, and we
	// continue the sequence so ids stay monotonic from the client's view. The
	// state itself is re-synced by the fresh snapshot below — relay frames
	// (driver_location/eta) are latest-wins, so nothing meaningful is missed.
	var seq int64
	if lid := r.Header.Get("Last-Event-ID"); lid != "" {
		if n, perr := strconv.ParseInt(lid, 10, 64); perr == nil && n >= 0 {
			seq = n + 1
		}
	}

	// send serializes all SSE writes: trip events and driver-position frames are
	// delivered on separate NATS callback goroutines that share this writer.
	var sendMu sync.Mutex
	send := func(payload any) {
		b, _ := json.Marshal(payload)
		sendMu.Lock()
		fmt.Fprintf(w, "id: %d\ndata: %s\n\n", seq, b)
		seq++
		flusher.Flush()
		sendMu.Unlock()
	}

	// Initial snapshot (US-050).
	send(map[string]any{"type": "snapshot", "trip": tripToJSON(trip)})

	// If already terminal, stream is done.
	if trip.IsTerminal() {
		return
	}

	// Track the trip's current state so ETA targets the right leg. Starts from
	// the snapshot and advances as trip.* events arrive.
	var stateMu sync.Mutex
	currentState := trip.State
	setState := func(s domain.TripState) {
		stateMu.Lock()
		currentState = s
		stateMu.Unlock()
	}

	// maybeEmitETA recomputes and pushes an `eta` frame, throttled to one per
	// etaThrottle. Target: pickup while MATCHED/ARRIVING, dropoff while IN_PROGRESS.
	var etaMu sync.Mutex
	var lastETA time.Time
	maybeEmitETA := func(driverLat, driverLng float64) {
		if h.maps == nil {
			return
		}
		stateMu.Lock()
		st := currentState
		stateMu.Unlock()

		var target domain.Location
		switch st {
		case domain.TripStateMatched, domain.TripStateArriving:
			target = trip.Pickup
		case domain.TripStateInProgress:
			target = trip.Dropoff
		default:
			return
		}

		etaMu.Lock()
		if !lastETA.IsZero() && time.Since(lastETA) < etaThrottle {
			etaMu.Unlock()
			return
		}
		lastETA = time.Now()
		etaMu.Unlock()

		dur, poly, err := h.maps.Route(r.Context(), driverLat, driverLng, target.Lat, target.Lng)
		if err != nil {
			return
		}
		send(map[string]any{"type": "eta", "data": map[string]any{
			"eta_seconds": dur,
			"polyline":    poly,
		}})
		metrics.Frame("trip", "eta")
	}

	// Subscribe (at most once) to the assigned driver's live positions.
	var driverMu sync.Mutex
	var driverSub *nats.Subscription
	subscribeDriver := func(driverID string) {
		if driverID == "" {
			return
		}
		driverMu.Lock()
		defer driverMu.Unlock()
		if driverSub != nil {
			return
		}
		sub, subErr := h.nc.Subscribe("location.driver."+driverID, func(msg *nats.Msg) {
			send(map[string]any{"type": "driver_location", "data": json.RawMessage(msg.Data)})
			metrics.Frame("trip", "driver_location")
			var pos struct {
				Lat float64 `json:"lat"`
				Lng float64 `json:"lng"`
			}
			if json.Unmarshal(msg.Data, &pos) == nil {
				maybeEmitETA(pos.Lat, pos.Lng)
			}
		})
		if subErr == nil {
			driverSub = sub
		}
	}
	// Driver may already be assigned when the stream opens (MATCHED/ARRIVING/...).
	subscribeDriver(trip.DriverID)
	defer func() {
		driverMu.Lock()
		if driverSub != nil {
			_ = driverSub.Unsubscribe()
		}
		driverMu.Unlock()
	}()

	// Subscribe to all trip.* NATS subjects for this trip (US-048).
	sub, err := h.nc.Subscribe("trip.>", func(msg *nats.Msg) {
		var payload map[string]json.RawMessage
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			return
		}
		rawID, ok := payload["trip_id"]
		if !ok {
			return
		}
		var id string
		if err := json.Unmarshal(rawID, &id); err != nil || id != tripID {
			return
		}
		eventType := strings.TrimPrefix(msg.Subject, "trip.")
		send(map[string]any{"type": eventType, "data": json.RawMessage(msg.Data)})

		// Advance the tracked state so ETA targets the correct leg.
		switch eventType {
		case "TripMatched":
			setState(domain.TripStateMatched)
			// When the driver is assigned, start relaying their positions.
			if raw, ok := payload["driver_id"]; ok {
				var driverID string
				if json.Unmarshal(raw, &driverID) == nil {
					subscribeDriver(driverID)
				}
			}
		case "TripArriving":
			setState(domain.TripStateArriving)
		case "TripInProgress":
			setState(domain.TripStateInProgress)
		}
	})
	if err != nil {
		return
	}
	defer func() { _ = sub.Unsubscribe() }()

	<-r.Context().Done()
}
