# ADR-008: Flutter map-provider abstraction (OSM default, Google optional)

- **Status:** Accepted
- **Date:** 2026-06-17
- **Context:** The rider/driver apps need a map (markers, polylines, camera, current location) plus
  place search. We want zero-setup local/CI dev (no API keys) but a production-grade provider when
  keys are available, without rewriting UI.
- **Decision:** Introduce a provider abstraction under `mobile/lib/core/maps/`:
  - `MapProvider` interface: map widget factory, camera control, add/update marker, draw polyline,
    current location, and place autocomplete/resolve.
  - `osm_map_provider` (default) — `flutter_map` + OpenStreetMap tiles, **keyless**.
  - `google_map_provider` — `google_maps_flutter`, used only when selected.
  - Selected by `--dart-define=MAP_PROVIDER` (default `osm`); a Riverpod
    `mapProviderProvider` returns the chosen implementation.
  - **Autocomplete/geocode go through our own backend `/v1/maps/*` for both providers**, so the app
    never holds a third-party key; only map *tiles* differ (OSM keyless vs Google tiles needing a key).
  - Device GPS is already abstracted via `core/location/LocationService` (geolocator; reads emulator
    mock — see ADR notes and `docs/dev/emulator-gps.md`).
- **Consequences:**
  - (+) `flutter run` works with no secrets; swapping providers is config-only.
  - (+) UI/notifiers test against a fake `MapProvider` — no tiles, GPS, or network in CI.
  - (−) Two map implementations to maintain; OSM tile usage policy/rate limits apply for dev/demo.
- **Alternatives:** Google-only (forces a key for all dev, costs from day one). OSM-only (no
  production-grade tiles/styling/traffic). A single provider hard-wired (couples UI to an SDK).
