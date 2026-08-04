# US-020 — Driver accepts an offer (trip becomes MATCHED)

- **Epic:** E4 · **Feature:** F03/F06 · **Service:** trip-service + matching-service · **Points:** 5
- **Depends on:** US-018, US-030 (offer made), F04/F05 · **Skill:** go-tdd-backend
- **Tasks elaborated in:** `../tasks/` (T-020-1 … T-020-5)

## Story
As a **driver**, I want to accept an offered trip so that I'm assigned and can drive to the rider.

## Acceptance criteria
```gherkin
Scenario: First acceptance wins
  Given a trip in MATCHING offered to driver D
  When driver D accepts within the offer deadline
  Then the trip transitions MATCHING -> MATCHED
  And driver D is assigned to the trip
  And a TripMatched event is emitted
  And any outstanding offers for that trip are cancelled

Scenario: Late or second acceptance loses
  Given a trip already MATCHED to driver D
  When another driver E attempts to accept the same trip
  Then E receives 409 (already taken)
  And the assignment is unchanged

Scenario: Acceptance after timeout is rejected
  Given an offer whose deadline has passed
  When the driver accepts
  Then the acceptance is rejected and the next candidate is/has been offered
```

## Tasks (see `../tasks/`)
- [ ] T-020-1 contract: `POST /v1/trips/{id}/accept`
- [ ] T-020-2 RED/GREEN: legal transition MATCHING→MATCHED in domain
- [ ] T-020-3 RED/GREEN: single-winner guarantee under concurrency (Redis atomic claim)
- [ ] T-020-4 RED/GREEN: cancel sibling offers + emit TripMatched
- [ ] T-020-5 integration: two concurrent accepts → exactly one 200, one 409

## Notes
The single-winner property is the crux. It must be proven with a concurrent test, not
assumed. See T-020-3.
