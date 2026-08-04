# US-018 — Rider creates a trip from a quote

- **Epic:** E4 · **Feature:** F03 · **Service:** trip-service · **Points:** 5
- **Depends on:** US-017 (quote), F00 · **Skill:** openapi-contract, go-tdd-backend

## Story
As a **rider**, I want to confirm my quote so that a trip is created and matching begins.

## Acceptance criteria
```gherkin
Scenario: Valid quote creates a trip in REQUESTED then MATCHING
  Given a valid, unexpired quote for my pickup/dropoff
  When I POST /v1/trips referencing that quote id
  Then I receive 201 with a trip in state REQUESTED
  And a TripRequested event is emitted
  And the trip transitions to MATCHING and matching-service is asked to find a driver

Scenario: Expired quote is rejected
  Given an expired quote id
  When I POST /v1/trips referencing it
  Then I receive 409 and no trip is created

Scenario: Idempotent creation
  Given I retry POST /v1/trips with the same Idempotency-Key
  Then the same trip is returned and no second trip is created
```

## Tasks
- [ ] `POST /v1/trips` contract in `api/openapi/trip-service.yaml` (incl. Idempotency-Key). *(openapi-contract)*
- [ ] RED: domain test — trip starts REQUESTED; REQUESTED→MATCHING legal; expired quote rejected.
- [ ] GREEN: implement trip creation + state init + event append.
- [ ] RED: idempotency test (same key → same trip) using the shared middleware.
- [ ] GREEN: apply idempotency middleware to the endpoint.
- [ ] RED: integration test — creating a trip triggers a FindDriver gRPC call (matching mocked).
- [ ] GREEN: wire trip-service → matching gRPC; emit TripRequested/TripMatching events.
- [ ] DoD; commit `feat(trip): create trip from quote (US-018)`.
