# 06 — Non-Functional Requirements (the bar you must clear)

These are testable targets. Where a number appears, it belongs in a test or a load
profile, not just prose. Agents treat NFRs as acceptance criteria for the platform.

## Performance & latency
- **Quote (`POST /v1/quotes`)** p95 < 300 ms.
- **Create trip → first driver offered** p95 < 5 s under nominal supply.
- **`NearbyDrivers` query** p95 < 50 ms for a city cell (Redis geo path).
- **Live trip location update → client** end-to-end < 2 s.

## Scalability
- Matching and location services scale **horizontally and shard by region**; no global lock.
- Stateless services (gateway, pricing) scale by replica count behind round-robin.
- Target a single region handling 10k concurrent active trips on commodity nodes (a design
  goal that informs choices; not load-tested locally).

## Availability & resilience
- No single service outage takes down trip creation except trip-service itself.
- gRPC calls have timeouts + bounded retries with jittered backoff; matching and pricing
  sit behind **circuit breakers** with sane fallbacks (e.g. no surge if pricing degraded).
- Event consumers are **idempotent** and survive at-least-once delivery and reordering.
- The trip state machine is the source of truth, so a dropped event can be re-derived/replayed.

## Correctness — money (highest priority)
- A completed trip is charged **exactly once**. Every PSP mutation is keyed by
  `idempotency_key = hash(trip_id, intent)`; retries are safe.
- The ledger is **double-entry**: for every charge, Σ debits == Σ credits (an invariant test).
- No floating-point money anywhere — integer minor units + ISO currency code.
- A failed capture never silently drops; it lands in a dead-letter state with an alert.

## Security & privacy
- All edge traffic over TLS; JWT access tokens short-lived, refresh tokens rotating + revocable.
- Authorization checked at the gateway *and* re-checked in services (defense in depth).
- PII (phone, location history, payment tokens) encrypted at rest; PSP card data never
  touches our DB (tokenized at the provider).
- Driver document files in object storage with signed, expiring URLs.
- Audit log for admin/support actions and all money movements.

## Observability
- **Structured JSON logs** with a trace id on every line.
- **Distributed tracing** (OpenTelemetry) spanning gateway → gRPC → event consumers.
- **RED metrics** (Rate, Errors, Duration) per endpoint + business metrics
  (trips/min, match success rate, surge level, capture failure rate).
- Every alert maps to a runbook (created alongside the service).

## Idempotency contract (edge)
- All mutating public endpoints accept an `Idempotency-Key` header. The gateway/service
  stores `(key → response)` for a TTL and replays the stored response on retry. This is a
  reusable middleware, not per-endpoint logic.

## Accessibility & UX (frontend)
- Live-trip screen usable one-handed; high-contrast and screen-reader labelled.
- All user-facing strings localizable; times shown in the device's locale/timezone.

## How NFRs become work
Each NFR with a number has, or generates, a test or load profile. Cross-cutting ones
(idempotency middleware, tracing, structured logging, health endpoints) are their own
foundational stories under epic **E2 Platform Foundations** so they're built once and reused.
