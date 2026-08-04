# ADR-005: Server-Sent Events (SSE) for client real-time push

- **Status:** Accepted
- **Date:** 2026-06-17
- **Context:** Turning the MVP into an Uber-like app requires pushing trip-state changes,
  driver positions, and ETA updates to rider and driver apps in real time. The system
  already streams trip events over SSE at `GET /v1/trips/{id}/stream` (trip-service
  `internal/adapters/http/stream.go`), proxied by the gateway with its timeout middleware
  skipped. Client→server traffic (driver GPS ping, rider actions) is low-frequency
  request/response REST; only server→client needs to be pushed.
- **Decision:** Use **SSE** for all server→client push, terminated **in the owning service**
  and proxied transparently by the api-gateway (which only verifies JWT and injects
  `X-User-ID`/`X-User-Role`). Do **not** adopt WebSocket. Keep and extend the existing SSE path.
  - **Critical implementation constraint:** every `http.ResponseWriter` wrapper in a service's
    middleware chain MUST preserve `http.Flusher`. `pkg/metrics.statusRecorder` embedded the
    `http.ResponseWriter` interface (which hides `Flush`), so chi's downstream
    `WrapResponseWriter` detected no Flusher and downgraded to a non-flushing writer — SSE failed
    with "streaming not supported". Fixed by implementing `Flush()` on the wrapper (delegating to
    the underlying writer). Any future wrapper must do the same; covered by
    `TestMiddleware_PreservesFlusher`.
- **Consequences:**
  - (+) Reuses a proven, already-working transport; runs over plain HTTP/1.1; auto-reconnects with
    `Last-Event-ID`; trivially proxied by the existing `httputil.ReverseProxy`.
  - (+) Gateway stays stateless and dumb; fan-out/subscription logic lives next to the domain.
  - (−) Unidirectional only (fine — no high-rate client→server channel exists).
  - (−) Each open stream holds a goroutine + NATS subscription; must bound concurrent streams and
    expose an active-stream gauge.
- **Alternatives:** WebSocket (bidirectional framing, custom heartbeats, gateway upgrade handling —
  unjustified for a one-way push use case; recorded as a future option if driver GPS must move off
  REST). Long-polling (worse latency and more overhead than SSE).
