---
name: go-tdd-backend
description: >-
  Build and modify RideFlow's Go microservices the test-first way. Use this
  skill for ANY work inside services/* — adding a handler, a use-case, a
  repository, a gRPC method, an event consumer, or a domain rule. It carries the
  hexagonal package layout, the table-driven RED→GREEN→REFACTOR loop,
  testcontainers for Postgres/Redis/NATS, sqlc + pgx usage, and the
  money/time/ID conventions every service must follow. Load it BEFORE writing
  any Go code so you don't reinvent the structure or skip the failing test.
---

# Go TDD backend

You are writing one service at a time, one task at a time, test-first. Do not
open a code editor in your head and type a handler. Write the test that fails,
then make it pass.

## Before you write anything

1. Read the task file in `docs/agile/tasks/`. It names the story, the acceptance
   criteria, and the one TDD cycle you are closing.
2. Confirm the endpoint or message you touch already exists in `api/openapi/` (HTTP)
   or in the proto (gRPC). If it does not, stop and load `openapi-contract` first.
   Contract before code, always.
3. Identify the layer your change lives in (see layout below). A change usually
   touches exactly one layer at a time.

## Package layout (hexagonal, per service)

Every service under `services/<name>/` uses the same shape:

```
services/trip/
  cmd/server/main.go        # wiring only: config, deps, start
  internal/
    domain/                 # entities, value objects, state machines. NO imports of db/http.
    app/                    # use-cases (orchestration). Depends on ports, not adapters.
    ports/                  # interfaces: Repository, EventPublisher, Clock, IDGen
    adapters/
      http/                 # chi handlers -> call app use-cases
      grpc/                 # grpc server -> call app use-cases
      postgres/             # sqlc-generated + repo impl of ports.Repository
      events/               # NATS publisher/consumer impl of ports
  migrations/               # forward-only SQL, NNNN_description.up.sql
  sqlc.yaml
```

Dependency rule: `domain` knows nothing; `app` knows `domain`+`ports`; `adapters`
know `app`+`ports`. Imports point inward only. If an adapter import shows up in
`domain`, the design is wrong.

## The loop

**RED.** Write the smallest test that expresses the next bit of acceptance
criteria, and watch it fail for the right reason.

- Domain/app logic → pure unit test, table-driven, no I/O.
- Repository/adapter → integration test with a real dependency via testcontainers.

Table-driven is the default for domain logic:

```go
func TestQuote_Total(t *testing.T) {
    tests := []struct {
        name     string
        base, perKm, km int64
        want     int64
    }{
        {"zero distance", 200, 100, 0, 200},
        {"two km", 200, 100, 2, 400},
    }
    for _, tc := range tests {
        t.Run(tc.name, func(t *testing.T) {
            got := Quote{Base: tc.base, PerKm: tc.perKm}.Total(tc.km)
            if got != tc.want {
                t.Fatalf("Total(%d) = %d, want %d", tc.km, got, tc.want)
            }
        })
    }
}
```

Run it: `go test ./... -run TestQuote_Total -count=1` and confirm it fails.

**GREEN.** Write the least code that passes. No speculative generality.

**REFACTOR.** Clean names, extract, dedupe — with the test still green. Run
`go vet ./...` and `gofmt -l .` (must print nothing).

Never skip RED. A test that never failed proves nothing.

## Integration tests with testcontainers

Adapter and repository tests run against the real engine, not a mock. Spin it up
once per package with `TestMain`.

```go
func TestMain(m *testing.M) {
    ctx := context.Background()
    pg, _ := postgres.Run(ctx, "postgis/postgis:16-3.4",
        postgres.WithDatabase("rideflow"), postgres.WithUsername("t"), postgres.WithPassword("t"),
        testcontainers.WithWaitStrategy(wait.ForListeningPort("5432/tcp")))
    dsn, _ := pg.ConnectionString(ctx, "sslmode=disable")
    runMigrations(dsn) // golang-migrate, forward-only
    testDSN = dsn
    code := m.Run()
    _ = pg.Terminate(ctx)
    os.Exit(code)
}
```

Mock only what crosses a network you don't own (the PSP, the maps provider).
Everything you own — Postgres, Redis, NATS — runs for real in a container.

## Data access

- `pgx/v5` for the driver, `sqlc` to generate typed query code from
  `internal/adapters/postgres/queries/*.sql`. Regenerate with `sqlc generate`.
- The repo struct implements a `ports.Repository` interface; the use-case never
  imports `pgx`.
- Migrations are forward-only, numbered `0001_init.up.sql`, applied with
  `golang-migrate`. Never edit a shipped migration; add a new one.

## Conventions you must not break

- **Money** is `int64` minor units plus an ISO-4217 currency string. Never a
  float, never a bare int without currency. A `Money` value object lives in
  `domain`.
- **Time** is UTC everywhere; store `timestamptz`; inject a `ports.Clock` so
  tests control "now".
- **IDs** are UUIDv7 (time-ordered) generated through a `ports.IDGen` port.
- **Idempotency**: every mutating HTTP handler honors the `Idempotency-Key`
  header — first writer wins, replays return the stored response. State changes
  emit events; consumers dedupe on event ID.
- **Errors** map to the `Error` schema in `api/openapi/common.yaml`. One problem
  shape across all services.

## Done

`go test ./... -race -count=1` green, `go vet` clean, `gofmt -l .` empty,
coverage on changed packages reported, the contract committed, and a conventional
commit referencing the story ID (e.g. `feat(trip): single-winner accept (US-020)`).
