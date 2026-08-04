# F05 — Nearby-Driver Geospatial Query

- **Epic:** E3 · **Release:** R1 · **Services:** location-service
## Description
Answer "which available drivers are within radius R of point P, ranked by ETA?" fast,
backed by Redis geo (`GEOSEARCH`) with ETA enrichment from the maps stub.

## User stories
- US-027 — Query nearby available drivers for a pickup point + product type
- US-028 — Rank candidates by ETA, not just straight-line distance
- US-029 — Filter to eligible drivers only (approved, right product, not on a trip)

## Feature acceptance criteria
- Returns candidates within R ordered by ETA; p95 < 50 ms for a city cell.
- Excludes ineligible/busy drivers.
- Deterministic against a fixed fixture so matching tests are stable.

## Out of scope
The offer protocol itself (F06); cross-region sharding tuning.
