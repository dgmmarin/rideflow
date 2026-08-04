# F04 — Driver Online/Offline & Live Location

- **Epic:** E3 Matching & Dispatch · **Release:** R1 · **Services:** location-service, gateway(WS)
## Description
A driver toggles availability and streams location pings while online. Positions are stored
in Redis geo sets (ephemeral) for fast nearby queries; going offline removes them.

## User stories
- US-023 — Driver goes online (becomes discoverable)
- US-024 — Driver streams location pings via WebSocket
- US-025 — Driver goes offline (removed from discovery)
- US-026 — Stale positions expire automatically

## Feature acceptance criteria
- An online driver's latest position is queryable within ~1s of a ping.
- Offline or stale (TTL-expired) drivers are not returned by nearby queries.
- Location data is never written to Postgres (ephemeral by design).

## Out of scope
Trip-time navigation/route guidance, location history/analytics.
