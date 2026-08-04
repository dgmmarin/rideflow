# Docker — running RideFlow locally

One command brings up the whole platform: the API gateway, nine services, and
the infrastructure they depend on (Postgres + PostGIS, Redis, NATS/JetStream),
plus local stubs for the payment provider and the maps provider.

## Layout

| File | Purpose |
|---|---|
| `docker-compose.yml` | Source of truth for the local topology — infra, stubs, gateway, services. |
| `docker-compose.dev.yml` | Overlay that swaps each service to hot-reload (`air`) for the inner loop. |
| `services/Dockerfile.go.template` | One multi-stage, non-root image used by every Go service via the `SERVICE` build arg. |

## Run the full stack

```bash
cd docker
docker compose up --build
```

Services start only after their dependencies report healthy: infra first, then
core services, then the gateway. The gateway is the only port published to the
host (`8080`).

## Run just infrastructure

Useful when you're running a service from your IDE against containerized deps:

```bash
docker compose up postgres redis nats
```

## Dev loop (hot reload)

```bash
docker compose -f docker-compose.yml -f docker-compose.dev.yml up
```

Edits under `services/<name>/` trigger `air` to rebuild and restart that service
in place. Requires a `.air.toml` per service (the `go-tdd-backend` skill scaffolds
it).

## Smoke test (prove it came up)

A bring-up task is not done until these pass:

```bash
docker compose up -d
curl -fsS localhost:8080/readyz        # gateway + its deps are ready
curl -fsS localhost:8080/v1/products   # a trivial read path returns 200
```

If a service stays unhealthy past its retries, inspect it:

```bash
docker compose ps                 # who is unhealthy
docker compose logs -f trip       # why
```

## Conventions

- **Non-root, minimal images.** The runtime stage is distroless; there is no
  shell in a service container. Debug via logs or `docker compose run`.
- **Config via environment only.** No secrets baked into images; the dev JWT key
  and stub URLs are injected through compose.
- **Named volumes** (`pgdata`, `redisdata`) persist across `up`/`down`. Wipe with
  `docker compose down -v`.
- **One template, many services.** Don't fork a Dockerfile per service — pass a
  different `SERVICE` build arg.

## Troubleshooting

| Symptom | Likely cause |
|---|---|
| Service stuck "starting" | Its `/readyz` can't reach a dep; check the dep is healthy and the URL env is right. |
| `SERVICE build-arg is required` | A service entry is missing its `args: { SERVICE: ... }`. |
| Port 8080 in use | Another process holds it; stop it or remap the gateway port. |
| Slow first build | Go module download; cached on subsequent builds via the build layer / `gomodcache` volume. |
