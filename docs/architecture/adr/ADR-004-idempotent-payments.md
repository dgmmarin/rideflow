# ADR-004: Idempotent payments with a double-entry ledger

- **Status:** Accepted
- **Date:** 2026-06-05
- **Context:** At-least-once events + network retries mean any payment operation may be attempted
  more than once. Double-charging a rider is unacceptable; losing a capture is unacceptable.
- **Decision:** Every PSP-mutating call is keyed by `idempotency_key = hash(trip_id, intent)`.
  Record money movements as balanced double-entry `ledger_entries` (Σdebits == Σcredits, enforced
  by an invariant test and a DB check). Failed captures move to a dead-letter state with an alert,
  never a silent drop. Money is integer minor units + currency.
- **Consequences:**
  - (+) Retries are safe by construction; the ledger gives a full, auditable money trail.
  - (+) Reconciliation against the PSP is straightforward.
  - (−) More schema and discipline; every payment story carries an idempotency + ledger test.
- **Alternatives:** Rely on PSP idempotency only (insufficient for our internal state + payouts),
  or a single-entry balance column (no audit trail, hard to reconcile).
