# F16 — Refunds & Cancellation Charges

- **Epic:** E6 · **Release:** R2 · **Services:** payment-service
## Description
Apply cancellation fees (from F09) via partial capture, and let support issue refunds on a
captured charge — all idempotent and ledger-backed.

## User stories
- US-067 — Partial-capture a cancellation fee on a voided authorization
- US-068 — Support issues a full or partial refund on a captured charge
- US-069 — Refund/charge changes write balanced ledger entries

## Feature acceptance criteria
- A cancellation with a fee captures exactly the fee, not the full estimate.
- Refunds are idempotent and never exceed the captured amount.
- Ledger stays balanced after every operation.

## Out of scope
Automated dispute/chargeback handling.
