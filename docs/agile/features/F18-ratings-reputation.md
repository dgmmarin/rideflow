# F18 — Two-Way Ratings & Reputation

- **Epic:** E7 Trust, Safety & Comms · **Release:** R3 · **Services:** rating-service
## Description
After a trip completes, both rider and driver can rate each other 1–5. A rolling reputation
per user is maintained and can gate matching eligibility.

## User stories
- US-073 — Rate the other party after a completed trip (1–5 + optional comment)
- US-074 — A rating window opens on TripCompleted and closes after a TTL
- US-075 — Rolling reputation updates from new ratings
- US-076 — Low reputation can make a driver ineligible to match

## Feature acceptance criteria
- A rating is allowed only for participants of a completed trip, once each.
- Reputation = rolling aggregate; recomputation from the rating log is deterministic.
- A configurable threshold can flag/suspend low-reputation drivers.

## Out of scope
Review moderation, detailed category ratings.
