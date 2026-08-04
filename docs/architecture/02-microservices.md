# 02 — Microservice Catalog

Each service below lists its **responsibility**, its **public surface** (the API or
events it offers), what it **depends on**, and its **data store**. This is the
authoritative map; the OpenAPI files in `api/openapi/` are the authoritative contracts
for anything exposed at the edge.

A guiding rule: a service is justified only if it has a distinct reason to change or
to scale. Where two candidate services would always change together, they're one service.

---

## api-gateway
- **Responsibility:** Single edge. TLS termination, routing to services, JWT verification,
  rate limiting, request/response logging, WebSocket fan-in for live trip updates.
- **Surface:** All public REST endpoints (sum of the OpenAPI files) + `wss://…/v1/trips/{id}/stream`.
- **Depends on:** auth (verify), and routes to every other service.
- **Data:** none of its own (stateless; rate-limit counters in Redis).
- **Scaling:** horizontal, stateless.

## auth-service
- **Responsibility:** Identity and credentials. Phone+OTP signup/login, password (optional),
  refresh/rotate JWT, revoke sessions, role claims (rider/driver/admin).
- **Surface:** `auth-service.yaml` — `/v1/auth/otp`, `/v1/auth/verify`, `/v1/auth/refresh`, `/v1/auth/logout`.
- **Depends on:** SMS gateway (OTP), user-service (create profile on first login, via event).
- **Data:** Postgres (`credentials`, `sessions`, `otp_challenges`).
- **Notes:** Issues short-lived access JWT + long-lived rotating refresh token. Signs an
  internal identity header services trust.

## user-service
- **Responsibility:** Rider & driver profiles, driver documents (license, insurance) and their
  verification state, vehicles. Not auth.
- **Surface:** `user-service.yaml` — `/v1/me`, `/v1/drivers/{id}`, `/v1/drivers/{id}/documents`, `/v1/vehicles`.
- **Depends on:** object storage for document files (out of scope locally; stub).
- **Data:** Postgres (`profiles`, `driver_profiles`, `documents`, `vehicles`).
- **Events:** emits `DriverApproved`, `DriverSuspended` (matching listens).

## location-service
- **Responsibility:** Ingest driver location pings; answer "which available drivers are within
  R of point P, ordered by ETA?" Latency-critical.
- **Surface:** internal gRPC `UpdateLocation`, `NearbyDrivers`. Driver pings arrive via gateway WS → here.
- **Depends on:** maps provider (ETA), Redis.
- **Data:** Redis geo sets keyed by city cell; no durable store (positions are ephemeral).
- **Events:** publishes each accepted position to the **core-NATS** subject
  `location.driver.<driverId>` (`{driver_id, lat, lng, at}`) for live rider tracking. Core NATS,
  **not** JetStream — at-most-once is fine for ephemeral GPS; the trip SSE handler subscribes for
  the assigned driver and relays it (ADR-006).
- **Scaling:** sharded by geographic region.

## matching-service
- **Responsibility:** Given a trip request, select candidate drivers (via location-service),
  rank them, and run the **offer protocol**: offer to best driver, wait N seconds, on
  decline/timeout offer the next. Emits the result.
- **Surface:** internal gRPC `FindDriver(tripId, pickup, productType)`; consumes `DriverDeclined`,
  `OfferTimedOut`; emits `TripOffered`, `TripMatched`, `NoDriversAvailable`.
- **Depends on:** location-service, user-service (driver eligibility).
- **Data:** Redis (in-flight offers, with TTL); no durable trip data (trip-service owns that).

## trip-service
- **Responsibility:** The trip state machine and history. Creates trips, orchestrates quote +
  matching, advances state on driver/rider actions, computes final fare via pricing, closes the trip.
- **Surface:** `trip-service.yaml` — `/v1/trips` (create), `/v1/trips/{id}`, `/v1/trips/{id}/cancel`,
  driver actions `/v1/trips/{id}/accept|arrive|start|complete`.
- **Depends on:** pricing (gRPC), matching (gRPC), emits the trip event stream.
- **Data:** Postgres (`trips`, `trip_events` as an append-only log). State transitions are
  validated in the domain layer — see `03-data-model.md` for the allowed transitions.
- **Notes:** Source of truth for trip state. Downstream services rebuild their view from its events.

## pricing-service
- **Responsibility:** Deterministic fare math. Upfront estimate (distance/time/product), live
  **surge multiplier** by area, and the final fare reconciliation after a trip.
- **Surface:** `pricing-service.yaml` — `/v1/quotes` (estimate); internal gRPC `Quote`, `FinalFare`.
- **Depends on:** maps (distance/duration), reads demand signal from matching/location for surge.
- **Data:** Postgres (`fare_rules`, `surge_snapshots`).
- **Notes:** Pure functions where possible so fares are reproducible and testable from a fixture.

## payment-service
- **Responsibility:** Move money exactly once. Pre-authorize at trip start, capture final fare on
  completion, refunds, driver payouts, and a double-entry **ledger**.
- **Surface:** `payment-service.yaml` — `/v1/payment-methods`, `/v1/payments/{tripId}`, `/v1/payouts`.
- **Depends on:** PSP (Stripe-like), consumes `TripCompleted`/`TripCancelled`, emits `PaymentCaptured`/`PaymentFailed`.
- **Data:** Postgres (`payment_methods`, `charges`, `ledger_entries`, `payouts`).
- **Notes:** Every external PSP call is keyed by an idempotency key derived from `(tripId, intent)`.

## rating-service
- **Responsibility:** Two-way ratings after a trip; rolling reputation per user.
- **Surface:** `rating-service.yaml` — `/v1/trips/{id}/rating`; internal `GetRating(userId)`.
- **Depends on:** consumes `TripCompleted` (to open a rating window).
- **Data:** Postgres (`ratings`, `reputation`).

## notification-service
- **Responsibility:** Turn events into messages. Pure consumer; no API that clients call.
- **Surface:** consumes most trip/payment events; calls APNs/FCM/SMS.
- **Depends on:** push + SMS providers.
- **Data:** Postgres (`device_tokens`, `notification_log`).

---

## Service-to-service call rules

- A call on the **rider-visible critical path** (create trip, quote, match, accept) is **gRPC**
  with a tight timeout and a fallback.
- A **reaction to a fact** (completed → capture payment, completed → request rating, anything → notify)
  is an **event**. Consumers are idempotent and may process out of order.
- No service queries another service's database. Ever. Cross-service data travels by API or event.

## Mapping services to the backlog

| Service | Primary epics (see `02-epics.md`) |
|---|---|
| auth, user | E1 Identity & Onboarding |
| location, matching | E3 Matching & Dispatch |
| trip | E4 Trip Lifecycle |
| pricing | E5 Pricing & Surge |
| payment | E6 Payments & Payouts |
| rating, notification | E7 Trust, Safety & Comms |
| api-gateway | E2 Platform Foundations |
