# F11 — Upfront Quote

- **Epic:** E5 Pricing & Surge · **Release:** R1 · **Services:** pricing-service
## Description
A deterministic fare estimate from distance, duration, product type, and base fare rules,
shown before the rider commits. Pure functions so quotes are reproducible and testable.

## User stories
- US-051 — Get a quote for pickup→dropoff and a product type
- US-052 — Quote is valid for a short TTL and referenced when creating a trip
- US-053 — Fare rules are configurable per product type

## Feature acceptance criteria
- `quote(distance, duration, product, rules) -> Money` is pure and unit-tested from fixtures.
- A quote has an id + expiry; trip creation rejects an expired quote.
- p95 < 300 ms.

## Out of scope
Surge (F12), final reconciliation (F13).
