# 00 — Architecture Overview

RideFlow is a real-time, two-sided marketplace. The architecture is driven by three
hard problems that everything else supports:

1. **Matching** — given a rider's pickup point, find and offer the trip to the best
   nearby available driver within seconds, over location data that changes constantly.
2. **The trip lifecycle** — a single trip moves through a strict state machine
   (requested → matched → accepted → arriving → in-progress → completed/cancelled)
   that must stay consistent across rider, driver, and billing even with flaky networks.
3. **Money** — fares are computed deterministically and charged exactly once, with a
   full audit trail.

## Style: microservices, contract-first, event-driven where it counts

We use **microservices** so that the matching path (latency-critical, scales with
demand) can be deployed and scaled independently of, say, payments (throughput-modest,
correctness-critical). Services are small, own their data, and communicate two ways:

- **Synchronous (gRPC)** for request/response inside the cluster (e.g. trip-service
  asks pricing-service for a quote).
- **Asynchronous (events on Kafka/NATS)** for state changes others react to (e.g.
  `TripCompleted` triggers payment capture and a rating prompt). This decouples the
  trip's happy path from slower downstream work.

The public edge is a single **API Gateway** exposing REST/JSON described by OpenAPI
3.1. Mobile clients only ever talk to the gateway.

See `adr/ADR-001-microservices-over-monolith.md` for why, and the trade-offs.

## The services (full catalog in `02-microservices.md`)

| Service | Owns | Why it's separate |
|---|---|---|
| api-gateway | Edge routing, auth verification, rate limiting | One front door; keeps clients simple |
| auth-service | Identity, sessions, OTP, JWT issuance | Security boundary, changes rarely |
| user-service | Rider & driver profiles, documents, vehicles | Profile CRUD, different scaling than trips |
| location-service | Live driver positions, geospatial queries | Write-heavy, Redis-backed, latency-critical |
| matching-service | Pairing riders to drivers, offer/decline | The core algorithm; scales with demand |
| trip-service | The trip state machine, history | Correctness-critical orchestrator |
| pricing-service | Fare estimates, surge, final fare | Pure-ish computation, independently tunable |
| payment-service | Charges, payouts, refunds, ledger | Money; strongest correctness + audit needs |
| rating-service | Two-way ratings, reputation | Async, non-blocking to the trip |
| notification-service | Push, SMS, email fan-out | Pure side-effect consumer of events |

## Request shape of the central flow (request a ride)

```
Rider app → api-gateway → trip-service
                              ├─ pricing-service  (gRPC: quote)
                              ├─ matching-service (gRPC: find+offer driver)
                              │       └─ location-service (gRPC: nearby drivers)
                              └─ emits TripRequested / TripMatched events
Driver app ← notification-service ← (TripOffered event)
Driver accepts → trip-service advances state → both apps get live updates (WebSocket via gateway)
```

The full design of this flow lives in `02-microservices.md` and is exercised by the
feature `F03-request-and-match-trip` in the agile docs.

## Data ownership

Each service owns its schema; **no service reads another's database**. Cross-service
reads happen via API or via events that carry the data the consumer needs. PostGIS
backs anything geospatial; Redis holds the hot, ephemeral driver-location grid;
Kafka/NATS is the event backbone. Details in `03-data-model.md`.

## Cross-cutting concerns

- **AuthN/Z:** gateway verifies JWT; services trust a signed propagated identity header.
- **Observability:** structured logs, OpenTelemetry traces across gRPC + events, RED metrics per service.
- **Idempotency:** all mutating edge endpoints accept an `Idempotency-Key`; payment is idempotent by construction (see `06-non-functional-requirements.md`).
- **Resilience:** timeouts + retries with backoff on gRPC, circuit breakers around matching/pricing, the trip state machine is the source of truth so a dropped event can be replayed.

## Reading order for an agent

1. This file → `01-c4-context-and-containers.md` (the pictures)
2. `02-microservices.md` (what each service does + its contract)
3. `03-data-model.md` (the schemas you'll migrate)
4. `06-non-functional-requirements.md` (the bar you must clear)
5. The relevant `adr/` decisions for the area you're touching
