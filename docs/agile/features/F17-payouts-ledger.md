# F17 — Driver Payouts & Ledger

- **Epic:** E6 · **Release:** R2/R3 · **Services:** payment-service
## Description
Accrue driver earnings per completed trip in the ledger and pay them out on a schedule via
the PSP, leaving a complete audit trail.

## User stories
- US-070 — Accrue driver earnings (fare minus platform fee) on completion
- US-071 — A driver views their earnings balance
- US-072 — Run a payout batch to eligible drivers (idempotent)

## Feature acceptance criteria
- Earnings = captured fare − platform fee, recorded as ledger entries.
- Payout batches are idempotent (re-running pays nobody twice).
- A driver's balance always equals the sum of their ledger entries.

## Out of scope
Instant payouts, tax document generation.
