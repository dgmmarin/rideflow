# 05 — Deployment & Docker

The local target is a single `docker compose up` that brings the whole platform to a
healthy state. The same images promote to Kubernetes later without change; only the
orchestration around them differs.

## Principles

- **One image per service**, built with a multi-stage Dockerfile: a `golang` build stage
  and a minimal final stage (distroless/static or alpine), running as a **non-root** user.
- **12-factor config:** every service reads config from env vars; no config baked into images.
- **Health checks:** each service exposes `/healthz` (liveness) and `/readyz` (readiness,
  e.g. DB reachable). Compose uses these to gate startup ordering.
- **Reproducible builds:** pinned base image digests, `go.sum` committed, vendored or
  module-cached dependencies.

## Compose topology

`docker/docker-compose.yml` defines:

- Infrastructure: `postgres` (with PostGIS), `redis`, `nats` (JetStream).
- Stubs: `psp-stub` (fake payment provider), `maps-stub` (fake routing/ETA) — so the
  platform runs offline and tests are deterministic.
- Application: `api-gateway` + the nine services.
- A `migrate` one-shot per service (or on-boot migration) to create schemas.

`docker/docker-compose.dev.yml` overlays hot-reload (mounted source + `air`) and exposes
debug ports for local development.

## Service Dockerfile template

A canonical multi-stage template lives at `docker/services/Dockerfile.go.template`. Agents
copy it per service and only adjust the binary name. See `skills/docker-ops` for the build
and run conventions and the compose smoke-test command used in the Definition of Done.

## Startup ordering

Compose `depends_on` + healthchecks enforce: infra (postgres/redis/nats) healthy →
migrations applied → services start → gateway last. Services also tolerate a not-yet-ready
dependency by failing readiness (not crashing) so the orchestrator can retry.

## Promotion path (informational)

| Concern | Local (compose) | Later (k8s) |
|---|---|---|
| Service | container | Deployment + HPA |
| Config | env in compose | ConfigMap / Secret |
| Networking | compose network | Service + Ingress (gateway) |
| Datastores | containers | managed Postgres/Redis, NATS operator |
| Health | healthcheck | liveness/readiness probes |

Keeping images orchestrator-agnostic now is what makes that promotion cheap. No service
assumes it's running under compose specifically.
