# F09 — Cancellation Rules & Fees

- **Epic:** E4 · **Release:** R1/R2 · **Services:** trip-service (+ payment for fee)
## Description
Either party can cancel; whether a fee applies depends on the from-state, who cancelled,
and elapsed time. Fee logic is a pure function so it's fully unit-testable.

## User stories
- US-043 — Rider cancels before match (free)
- US-044 — Rider cancels after match but within grace (free)
- US-045 — Rider cancels after grace (cancellation fee)
- US-046 — Driver cancels (no rider fee; may affect driver reputation)

## Feature acceptance criteria
- `cancellationFee(fromState, actor, elapsed)` returns the correct Money for each case
  (table-driven tests cover the matrix).
- A fee, when due, flows to payment-service for a partial capture (R2).

## Out of scope
Dispute resolution UI, fee appeals.
