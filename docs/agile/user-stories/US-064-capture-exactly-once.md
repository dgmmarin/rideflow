# US-064 — Capture final fare exactly once on completion

- **Epic:** E6 · **Feature:** F15 · **Service:** payment-service · **Points:** 8
- **Depends on:** US-063 (pre-auth), US-036 (TripCompleted), F00 events · **Skill:** go-tdd-backend
- **Highest-correctness story.** See `architecture/adr/ADR-004-idempotent-payments.md`.
- **Tasks elaborated in:** `../tasks/` (T-064-1 … T-064-6)

## Story
As the **platform**, I want to capture the rider's final fare exactly once when a trip
completes so that riders are never double-charged and no capture is ever lost.

## Acceptance criteria
```gherkin
Scenario: Happy path capture
  Given an AUTHORIZED charge for a trip with idempotency_key = hash(tripId,"capture")
  When a TripCompleted event with final fare F arrives
  Then the PSP capture is called once with key hash(tripId,"capture")
  And the charge transitions AUTHORIZED -> CAPTURED for amount F
  And balanced ledger entries are written (sum debits == sum credits)
  And a PaymentCaptured event is emitted

Scenario: Duplicate event does not double-charge
  Given the same TripCompleted event is delivered twice (at-least-once)
  When both are processed
  Then the PSP capture is invoked at most once (idempotency key dedupes)
  And the charge ends in CAPTURED exactly once
  And no duplicate ledger entries exist

Scenario: PSP failure is not lost
  Given the PSP returns a retryable error on capture
  When processing the event
  Then the charge moves to CAPTURE_FAILED (dead-letter) and an alert is recorded
  And the operation can be retried later without double-charging
```

## Tasks (see `../tasks/`)
- [ ] T-064-1 RED: ledger invariant test (Σdebits == Σcredits) as a reusable check
- [ ] T-064-2 RED/GREEN: idempotency-key derivation + dedup store
- [ ] T-064-3 RED/GREEN: capture transition AUTHORIZED→CAPTURED writing balanced entries
- [ ] T-064-4 RED/GREEN: duplicate-event dedup (PSP called ≤1, single ledger set)
- [ ] T-064-5 RED/GREEN: PSP failure → CAPTURE_FAILED + alert, retry-safe
- [ ] T-064-6 integration: deliver TripCompleted twice via the bus → exactly one capture

## Notes
Money is integer minor units + currency; no floats. The PSP stub must be configurable to
fail on demand so the failure path is testable deterministically.
