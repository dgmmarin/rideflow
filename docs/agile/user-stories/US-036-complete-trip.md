# US-036 — Driver completes the trip (final fare computed)

- **Epic:** E4 · **Feature:** F07 · **Service:** trip-service (+ pricing gRPC) · **Points:** 5
- **Depends on:** US-035 (start), F13 (final fare) · **Skill:** go-tdd-backend

## Story
As a **driver**, I want to end the trip so that the rider is charged the correct final fare
and we both can rate.

## Acceptance criteria
```gherkin
Scenario: Completion requires a final fare
  Given a trip in IN_PROGRESS
  When the driver completes it
  Then trip-service requests a final fare from pricing-service
  And only after receiving it does the trip transition to COMPLETED
  And a TripCompleted event carrying the final fare is emitted

Scenario: Illegal completion is rejected
  Given a trip in MATCHED (not yet started)
  When the driver attempts to complete it
  Then the transition is rejected with a clear error and no event is emitted

Scenario: Idempotent completion
  Given a trip already COMPLETED
  When the completion is replayed
  Then state is unchanged and TripCompleted is not emitted twice
```

## Tasks
- [ ] `POST /v1/trips/{id}/complete` contract. *(openapi-contract)*
- [ ] RED: domain transition tests — IN_PROGRESS→COMPLETED legal; others rejected (table-driven).
- [ ] GREEN: implement transition with append-only event.
- [ ] RED: test that completion calls pricing.FinalFare and blocks on it (pricing mocked).
- [ ] GREEN: wire pricing gRPC; attach final fare to TripCompleted.
- [ ] RED: idempotent-replay test (no double emit).
- [ ] GREEN: guard emission via event-log projection.
- [ ] DoD; commit `feat(trip): complete trip with final fare (US-036)`.
