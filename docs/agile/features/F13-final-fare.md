# F13 — Final-Fare Reconciliation

- **Epic:** E5 · **Release:** R2 · **Services:** pricing-service
## Description
After a trip completes, compute the actual fare from the real distance/duration (which may
differ from the estimate) for capture by payments.

## User stories
- US-057 — Compute final fare from actual trip metrics
- US-058 — Reconcile against the upfront quote within tolerance rules
- US-059 — Expose the final fare to trip-service before TripCompleted is emitted

## Feature acceptance criteria
- `finalFare(actuals, rules, surge) -> Money` is pure and tested.
- Trip completion blocks on a final fare being available.
- Difference vs quote is recorded for audit.

## Out of scope
Fare disputes/adjustments by support (later).
