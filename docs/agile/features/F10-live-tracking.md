# F10 — Live Trip Tracking Stream

- **Epic:** E4 · **Release:** R1 · **Services:** gateway (WS), trip-service, location-service
## Description
While a trip is active, both apps subscribe to a live stream of trip state + driver position
over WebSocket (`wss://…/v1/trips/{id}/stream`).

## User stories
- US-047 — Rider subscribes to a trip stream and sees driver position update
- US-048 — Both parties receive state-change events (arriving/started/completed)
- US-049 — Stream authorizes only the trip's participants
- US-050 — Reconnect resumes without missing the latest state

## Feature acceptance criteria
- Position updates reach the client < 2s end-to-end.
- Only the rider and assigned driver can subscribe; others are rejected.
- After a reconnect the client receives the current state snapshot first.

## Out of scope
Historical playback of completed trips.
