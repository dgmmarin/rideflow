# ADR-006: Driver location relay over ephemeral core NATS

- **Status:** Accepted
- **Date:** 2026-06-17
- **Context:** Live tracking needs the assigned driver's position to reach the rider's map
  continuously. Today `location-service` writes driver positions to Redis (presence + geo) but
  publishes nothing — riders never see movement. Positions are high-frequency (~every few seconds),
  ephemeral, and per-driver.
- **Decision:** `location-service` publishes each accepted position to a **core NATS** subject
  `location.driver.<driverID>` with `{driver_id, lat, lng, at, trip_id?}`. The trip-service SSE
  handler, for a trip with an assigned driver in MATCHED/ARRIVING/IN_PROGRESS, also subscribes to
  that subject and forwards frames as `data: {type:"driver_location", ...}`. ETA is recomputed
  (throttled, ≥5–10s) by calling the maps service and pushed as `data: {type:"eta", ...}`.
  - Use **core NATS, not JetStream**: positions are fire-and-forget; losing one ping is fine, the
    next arrives in seconds. This keeps the durable TRIP JetStream bounded.
  - Live positions stay out of Postgres (consistent with the data model: positions live in Redis;
    NATS is only the transport).
- **Consequences:**
  - (+) One-line extension of the existing core-NATS subscribe pattern already in `stream.go`.
  - (+) JetStream storage stays small; no GPS history accrues.
  - (+) Any trip-service instance can serve any stream (it subscribes to NATS), so horizontal scaling
    needs no sticky sessions.
  - (−) At-most-once delivery for positions (acceptable). Stream handler must (re)subscribe when a
    driver is assigned mid-stream (on the `TripMatched` event).
- **Alternatives:** JetStream for positions (durable storage balloons; pointless for ephemeral data).
  Polling Redis from the rider app (latency, load, and re-implements push the client already has via SSE).
