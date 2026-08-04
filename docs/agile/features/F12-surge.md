# F12 — Surge Multiplier

- **Epic:** E5 · **Release:** R2 · **Services:** pricing-service
## Description
A demand/supply-based multiplier applied per area to the base quote, with the multiplier
shown transparently to the rider before they commit.

## User stories
- US-054 — Compute a surge multiplier for an area from demand/supply signal
- US-055 — Apply surge to a quote and show it explicitly
- US-056 — Cap surge at a configured maximum

## Feature acceptance criteria
- Multiplier is deterministic given a demand snapshot (testable from fixture).
- Rider sees the multiplier before confirming; it's recorded on the trip for audit.
- Surge never exceeds the configured cap.

## Out of scope
ML-based surge prediction, per-rider personalized pricing.
