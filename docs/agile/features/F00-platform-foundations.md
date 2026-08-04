# F00 — Platform Foundations (Walking Skeleton)

- **Epic:** E2 Platform Foundations · **Release:** R0 · **Services:** api-gateway, shared pkgs
- **Why first:** almost every other feature depends on these. Build the cross-cutting
  machinery once, correctly, and reuse it.

## Description
Stand up the thinnest end-to-end path through the system and the shared concerns every
service needs: a routing gateway, health endpoints, structured logging with trace IDs,
distributed tracing, an idempotency middleware, a small events package wrapping the broker,
and a `docker compose` stack (Postgres+PostGIS, Redis, NATS, PSP/maps stubs).

## User stories
- US-001 — Gateway routes a request to a service and returns its response
- US-002 — Every service exposes `/healthz` and `/readyz`
- US-003 — Requests carry a trace id propagated across gRPC and events
- US-004 — Logs are structured JSON including the trace id
- US-005 — Mutating endpoints honor an `Idempotency-Key` (shared middleware)
- US-006 — An `events` package publishes/consumes with at-least-once + idempotent consumers
- US-007 — `docker compose up` brings the stack to healthy with stubs

## Feature acceptance criteria
- A request to the gateway is routed, traced, logged, and returns within timeout.
- Re-sending a mutating request with the same `Idempotency-Key` returns the stored response,
  not a second effect (proven by test).
- `docker compose up` reaches healthy with no manual steps; tearing down loses no durable data
  on restart.

## Out of scope
Real PSP/maps integration (stubs only), k8s manifests, autoscaling.
