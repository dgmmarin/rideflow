# 01 — Roadmap (release plan)

The roadmap sequences epics into releases. Each release is a coherent, demoable
milestone, not a date. Earlier releases de-risk the hard problems first.

## R0 — Walking skeleton (foundations)
**Goal:** the thinnest end-to-end path that proves the architecture, with platform
concerns built once.
- E2 Platform Foundations: gateway, health endpoints, structured logging, tracing,
  idempotency middleware, the events package, the Docker compose stack with stubs.
- E1 (partial): phone+OTP auth and a minimal profile.
- **Demo:** a logged-in client hits the gateway, a trace spans gateway→service, compose
  brings everything up healthy.

## R1 — Request and match a ride (the core)
**Goal:** prove matching and the trip state machine.
- E3 Matching & Dispatch: driver online/offline, live location, nearby query, offer protocol.
- E4 Trip Lifecycle: create trip, state machine, accept/arrive/start/complete, cancel rules,
  live tracking stream.
- E5 (partial): upfront quote (no surge yet).
- **Demo:** rider requests → driver gets an offer → accepts → trip runs through to completed,
  both apps tracking live.

## R2 — Money
**Goal:** charge correctly, every time.
- E6 Payments & Payouts: payment methods, pre-auth at start, capture at completion, cancel
  fees, refunds, double-entry ledger, idempotency.
- E5 (rest): surge multiplier, final-fare reconciliation.
- **Demo:** a completed trip captures the correct fare exactly once; a retry doesn't double-charge.

## R3 — Trust, safety & polish
**Goal:** make it usable and trustworthy.
- E7 Trust, Safety & Comms: two-way ratings, reputation gating, push notifications,
  driver document verification flow.
- E1 (rest): full onboarding.
- **Demo:** complete rider+driver journey including ratings and notifications.

## Sequencing rationale
We deliberately solve **matching + trip state (R1)** before **money (R2)**: a wrong fare on
a trip that never matched is irrelevant, and the trip event stream that R1 produces is exactly
what payments and ratings consume in R2/R3. Foundations (R0) come first so idempotency,
tracing, and the event bus are reused rather than retrofitted.

## Dependency view
```mermaid
flowchart LR
    R0[R0 Foundations] --> R1[R1 Match & Trip]
    R1 --> R2[R2 Money]
    R1 --> R3[R3 Trust & Comms]
    R2 --> R3
```
