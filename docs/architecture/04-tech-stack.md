# 04 — Tech Stack & Rationale

Choices are justified against the three hard problems (matching latency, trip
correctness, money integrity) and against the constraint that the whole thing must
run on a laptop via `docker compose`.

## Backend — Go 1.22+

- **Why Go:** great concurrency story for the matching/dispatch path (goroutines +
  channels map cleanly onto the offer protocol), fast cold start and small images for
  Docker, a strong stdlib HTTP/gRPC story, and trivial single-binary deploys.
- **Per service:** one Go module, hexagonal-ish layout (`domain/`, `app/`, `adapters/`),
  framework code at the edges, domain logic pure and unit-tested.
- **Libraries (baseline, agents may justify others via ADR):**
  - HTTP: stdlib `net/http` + `chi` router at the edge.
  - gRPC: `google.golang.org/grpc` + protobuf for internal calls.
  - DB: `pgx` + `sqlc` (typed queries generated from SQL) — no heavyweight ORM.
  - Migrations: `golang-migrate`.
  - Config: env vars via `envconfig`; 12-factor.
  - Testing: stdlib `testing` (table-driven), `testify` for assertions, `testcontainers-go`
    for integration tests against real Postgres/Redis.

## Internal contracts — Protobuf / gRPC

Service-to-service calls are typed via protobuf. This gives generated clients, backward-
compatibility rules, and fast binary transport for the latency-sensitive matching path.

## Edge contracts — OpenAPI 3.1

Everything a mobile client touches is described in `api/openapi/`. Server stubs and the
Dart client are generated from these specs — the spec is the source of truth, not the
hand-written code. See `skills/openapi-contract`.

## Frontend — Flutter (Dart)

- **Why Flutter:** one codebase → iOS + Android, strong map/animation performance for the
  live-trip screen, hot reload speeds up the UI TDD loop.
- **One project, two flavors:** `rider` and `driver` flavors share a core package
  (models, API client, design system) and diverge only in feature modules.
- **State management:** Riverpod (testable, compile-safe providers).
- **Networking:** generated Dart client from OpenAPI + a thin repository layer; WebSocket
  for the live trip stream.
- **Maps:** a maps SDK behind an interface so it can be faked in widget tests.
- **Testing:** unit tests for logic, `flutter_test` widget tests for screens, a few
  integration tests for the request-a-ride happy path. See `skills/flutter-frontend`.

## Data layer

- **PostgreSQL 16 + PostGIS:** system of record for everything durable; PostGIS for
  pickup/dropoff geometry and matching candidate queries when Redis is cold.
- **Redis 7:** live driver-location geo sets (`GEOADD`/`GEOSEARCH`), in-flight match offers
  with TTL, rate-limit counters. Treated as disposable.
- **Kafka or NATS JetStream:** the event backbone. Local dev uses NATS JetStream (lighter);
  the abstraction is a small `events` package so the broker is swappable.

## Why not a monolith / why not serverless

- A **monolith** would couple the matching path's scaling to payments and bloat the deploy.
  Trade-off acknowledged in `adr/ADR-001`.
- **Serverless** fits poorly: matching holds short-lived stateful offer loops and needs warm,
  low-latency connections to Redis; cold starts would hurt the very path we care about.

## Local runtime

Docker images: distroless or `alpine` final stages, multi-stage builds, non-root user.
`docker compose` wires services + Postgres + Redis + NATS + a maps/PSP stub. One command
brings the platform up. See `docs/architecture/05-deployment-docker.md` and `docker/`.
