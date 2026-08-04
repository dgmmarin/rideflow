# US-017 — Rider gets an upfront quote

- **Epic:** E5 · **Feature:** F11 · **Service:** pricing-service · **Points:** 3
- **Depends on:** F00, maps-stub · **Skill:** openapi-contract, go-tdd-backend

## Story
As a **rider**, I want a price before I commit so that there are no surprises.

## Acceptance criteria
```gherkin
Scenario: Quote for a known route and product
  Given fare rules for product "economy"
  And the maps-stub returns distance 5.0 km and duration 12 min for the route
  When I POST /v1/quotes with pickup, dropoff, product "economy"
  Then I receive 200 with a fare in integer minor units and a currency
  And a quote id and an expiry timestamp
  And the fare equals base + perKm*5.0 + perMin*12 per the rules

Scenario: Quote expiry is enforced later at trip creation
  Given a quote that has expired
  When a trip is created referencing it
  Then trip creation is rejected (see US-018)
```

## Tasks
- [ ] Define `POST /v1/quotes` request/response in `api/openapi/pricing-service.yaml`. *(openapi-contract)*
- [ ] RED: pure `quote(distance, duration, product, rules) -> Money` table-driven test from fixtures.
- [ ] GREEN: implement the pure fare function (integer minor units only).
- [ ] RED: handler test with maps-stub returning fixed metrics → asserts fare + quote id + expiry.
- [ ] GREEN: implement handler; persist quote with TTL; return it.
- [ ] DoD incl. p95 budget noted; conventional commit `feat(pricing): upfront quote (US-017)`.
