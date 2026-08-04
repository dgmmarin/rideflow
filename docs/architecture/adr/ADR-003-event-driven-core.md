# ADR-003: Event-driven for reactions, synchronous for the critical path

- **Status:** Accepted
- **Date:** 2026-06-05
- **Context:** Some interactions must answer the user *now* (quote, match, accept); others are
  reactions that can happen slightly later (capture payment, request rating, send push).
- **Decision:** Use gRPC for the rider-visible critical path and an event bus (NATS JetStream
  locally) for reactions. trip-service is the source of truth and publishes the trip event stream;
  consumers are idempotent and tolerate at-least-once, out-of-order delivery.
- **Consequences:**
  - (+) The trip happy path doesn't wait on slow downstream work; downstream can fail/retry alone.
  - (+) New consumers (analytics, fraud) attach without touching the trip path.
  - (−) Eventual consistency must be designed for and tested (consumer idempotency tests).
- **Alternatives:** All-synchronous (simple to reason about, but couples trip latency to payments/
  notifications). All-async (loses the immediate answers the UX needs for quote/match).
