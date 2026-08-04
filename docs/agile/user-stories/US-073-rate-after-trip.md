# US-073 — Rate the other party after a completed trip

- **Epic:** E7 · **Feature:** F18 · **Service:** rating-service · **Points:** 3
- **Depends on:** US-036 (TripCompleted) · **Skill:** go-tdd-backend

## Story
As a **rider or driver**, I want to rate the other party after a trip so that good behavior
is rewarded and reputation is meaningful.

## Acceptance criteria
```gherkin
Scenario: Participant rates once
  Given a COMPLETED trip with rider R and driver D
  When R submits a rating of 5 for D
  Then the rating is stored
  And D's reputation is recomputed to include it
  And R cannot rate the same trip again (second attempt -> 409)

Scenario: Non-participant cannot rate
  Given a COMPLETED trip
  When a user who was neither rider nor driver submits a rating
  Then it is rejected with 403

Scenario: Rating window
  Given a TripCompleted event
  Then a rating window opens and closes after the configured TTL
  And ratings after the window are rejected
```

## Tasks
- [ ] `POST /v1/trips/{id}/rating` contract. *(openapi-contract)*
- [ ] RED: domain tests — participant-only, once-each, window enforcement, 1–5 bounds.
- [ ] GREEN: implement rating creation + guards.
- [ ] RED: reputation recompute test (deterministic from the rating log).
- [ ] GREEN: implement rolling reputation; consume TripCompleted to open the window.
- [ ] DoD; commit `feat(rating): rate after completed trip (US-073)`.
