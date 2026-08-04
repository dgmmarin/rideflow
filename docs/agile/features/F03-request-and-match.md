# F03 — Request a Ride & Match (central vertical slice)

- **Epic:** E4 Trip Lifecycle · **Release:** R1 · **Services:** trip-service (orchestrator),
  pricing, matching, location, gateway
- **This is the spine of the product.** It ties quote → create → match → offer → accept together.

## Description
A rider sets pickup and dropoff, sees an upfront quote, confirms, and the system matches them
to a nearby driver via the offer protocol. On acceptance the trip enters `MATCHED` and both
apps begin live tracking.

## User stories
- US-017 — Rider sets pickup/dropoff and gets a quote
- US-018 — Rider confirms and creates a trip (state REQUESTED → MATCHING)
- US-019 — System asks matching-service to find a driver
- US-020 — Driver receives an offer and accepts (trip → MATCHED)
- US-021 — No driver available → rider told, trip → NO_DRIVERS
- US-022 — Rider sees matched driver, vehicle, and ETA

## Feature acceptance criteria
- Creating a trip requires an accepted quote id; trip starts in REQUESTED.
- Within the supply, a driver is offered the trip; on accept the trip is MATCHED and both
  parties see each other.
- The whole path is traced end-to-end and has an integration test against the compose stack.

## Depends on
F00, F01, F02, F04, F05, F06, F11.

## Out of scope
Payment (F15), surge (F12) — quote here is base fare; cancellation (F09).
