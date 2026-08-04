# ADR-007: A real maps service with a keyless-default provider abstraction

- **Status:** Accepted
- **Date:** 2026-06-17
- **Context:** `maps-stub` is the generic health-only `services/stub` binary with a `/v1/route`
  haversine handler bolted on. Pricing depends on it for distance/duration; the rider app will need
  geocoding, place autocomplete, and route polylines. There is no real maps service and no contract.
- **Decision:** Add a real hexagonal Go service `services/maps` (in `go.work` + docker-compose,
  replacing `maps-stub`) with a driven-port provider abstraction:
  - Ports: `DirectionsProvider`, `GeocodeProvider`, `AutocompleteProvider`.
  - Adapters: `local` (deterministic, **keyless** — haversine distance, fixed avg-speed duration,
    great-circle polyline, a small seeded gazetteer for autocomplete/geocode) and `google` (Google
    Maps Platform: Directions, Geocoding, Places), selected by `MAPS_PROVIDER=local|google`
    (default `local`; forced to `local` when no `MAPS_API_KEY`).
  - Contract-first: new `api/openapi/maps-service.yaml` with `GET /v1/maps/route`,
    `/v1/maps/autocomplete`, `/v1/maps/place/{id}`, `/v1/maps/geocode`. Gateway proxies `/v1/maps/*`.
  - Redis cache keyed by request with a short TTL to bound provider cost.
- **Consequences:**
  - (+) `docker compose up` works with zero secrets; CI/offline dev is deterministic (seeded data,
    haversine). Production is a config flip (set key + `MAPS_PROVIDER=google`).
  - (+) Pricing keeps working — repoint `MAPS_URL` to `maps:8080` and `/v1/maps/route` (superset of
    today's `/v1/route`).
  - (−) Two route shapes to keep in sync until pricing migrates; provider cost/quota must be monitored
    in the `google` adapter.
- **Alternatives:** Keep the stub and call a provider directly from each service (spreads keys and
  caching across services, breaks contract-first). Client-side-only maps (pricing still needs server
  distance/duration; surfaces a key to the app).
