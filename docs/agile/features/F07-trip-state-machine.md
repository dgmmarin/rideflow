# F07 — Trip State Machine & Driver Actions

- **Epic:** E4 · **Release:** R1 · **Services:** trip-service
## Description
The authoritative trip lifecycle (see `architecture/03-data-model.md`). Driver actions
advance the state; illegal transitions are rejected; every transition is an append-only event.

## User stories
- US-034 — Driver marks arriving (MATCHED → ARRIVING)
- US-035 — Driver starts the trip (ARRIVING → IN_PROGRESS)
- US-036 — Driver completes the trip (IN_PROGRESS → COMPLETED, with final fare)
- US-037 — Illegal transitions are rejected with a clear error
- US-038 — State is rebuilt deterministically from the trip event log

## Feature acceptance criteria
- Only transitions defined in the state diagram are permitted (exhaustive unit tests).
- Completing requires a final fare from pricing before `TripCompleted` is emitted.
- Replaying the event log yields the same current state (idempotent projection).

## Out of scope
Cancellation fees (F09 owns the money side), payment capture (F15).
