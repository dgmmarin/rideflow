---
name: docker-ops
description: >-
  Containerize and run RideFlow locally. Use this skill for ANY work under
  docker/* or when a task touches Dockerfiles, docker-compose, service
  healthchecks, local infra (Postgres/PostGIS, Redis, NATS), or the PSP/maps
  stubs. It carries the multi-stage non-root Go image pattern, the compose
  topology and startup ordering, the /healthz + /readyz contract, hot-reload for
  dev, and the smoke test that proves the stack came up. Load it BEFORE editing
  any Docker file so images stay small, non-root, and reproducible.
---

# Docker ops

Goal: any engineer (or agent) runs `docker compose up` and gets the whole
platform — gateway, services, Postgres+PostGIS, Redis, NATS, and stubs for the
payment provider and maps — healthy and talking to each other.

## Service image: multi-stage, non-root

Every Go service builds from one template, `docker/services/Dockerfile.go.template`.
Builder compiles a static binary; final stage is minimal and runs as non-root.

```dockerfile
# build
FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG SERVICE
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" \
    -o /out/server ./services/${SERVICE}/cmd/server

# run
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/server /server
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/server"]
```

Rules: pin base tags, never run as root, copy only the binary into the final
stage, no build tools in the runtime image. One template, parameterized by
`SERVICE` build arg — don't fork a Dockerfile per service.

## Health contract

Every service exposes two endpoints and the compose healthcheck uses them:

- `/healthz` — process is alive (liveness). Cheap, no dependencies.
- `/readyz` — dependencies reachable (DB, Redis, NATS). Used to gate traffic.

```yaml
healthcheck:
  test: ["CMD", "/server", "-healthcheck"]   # or wget -qO- localhost:8080/readyz
  interval: 5s
  timeout: 3s
  retries: 10
```

Dependent services wait with `depends_on: { condition: service_healthy }` so the
gateway never starts before its backends are ready.

## Compose topology

`docker-compose.yml` is the source of truth for local infra:

- `postgres` (postgis/postgis:16-3.4) — one DB, schema-per-service or db-per-service.
- `redis` — match claims, idempotency cache, hot driver locations.
- `nats` (with JetStream) — the event bus.
- `psp-stub`, `maps-stub` — local fakes for the things we don't own.
- `gateway` + the nine services — each built from the template with its `SERVICE` arg.

`docker-compose.dev.yml` overlays hot reload (mount source, run `air`) for the
inner loop. Compose them: `docker compose -f docker-compose.yml -f docker-compose.dev.yml up`.

## Smoke test (prove it came up)

After `up`, a task is not done until the stack answers:

```bash
docker compose up -d
# wait for readiness, then probe through the gateway
curl -fsS localhost:8080/readyz
curl -fsS localhost:8080/v1/products    # a trivial read path returns 200
```

If any service is unhealthy after its retries, the smoke step fails and the task
is not done. Check logs with `docker compose logs <svc>`.

## Conventions

- Config via environment only (12-factor); no secrets baked into images.
- Each service gets its own DB credentials and its own NATS subject prefix.
- Local data lives in named volumes so a `down` doesn't wipe a dev DB unless you
  pass `-v`.
- Keep images lean: a service image should be tens of MB, not hundreds. If it's
  large, something from the build stage leaked in.

## Done

`docker compose up` reaches all-healthy, the smoke probes return 200, images are
non-root and small, and the change is a conventional commit referencing the story
(e.g. `chore(docker): healthcheck for trip svc (US-018)`).
