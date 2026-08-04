# F15 — Authorize at Start / Capture at Completion

- **Epic:** E6 · **Release:** R2 · **Services:** payment-service
- **Highest-correctness feature.** See `architecture/adr/ADR-004-idempotent-payments.md`.
## Description
Pre-authorize an estimated amount when a trip starts; capture the final fare when it
completes; void/partial-capture on cancellation. Every PSP call is idempotent; every move
writes balanced double-entry ledger rows.

## User stories
- US-063 — Pre-authorize estimated fare at trip start (idempotent)
- US-064 — Capture final fare on TripCompleted (idempotent, exactly once)
- US-065 — Write balanced ledger entries for every money movement
- US-066 — A failed capture goes to a dead-letter state + alert (never silent)

## Feature acceptance criteria
- Replaying TripCompleted does not double-charge (idempotency test).
- For every charge, Σdebits == Σcredits (ledger invariant test).
- Money is integer minor units + currency; no floats anywhere.
- A capture failure is observable and retryable, not lost.

## Out of scope
Payouts (F17), refunds (F16) — separate features that build on this.
