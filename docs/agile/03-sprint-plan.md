# 03 — Sprint Plan & Working Agreement

Two-week sprints. Story points use a modified Fibonacci scale (1, 2, 3, 5, 8, 13).
A point is relative effort, not hours. The plan below maps the first sprints onto the
roadmap; later sprints are planned at each review.

## Cadence
- **Sprint length:** 2 weeks.
- **Ceremonies:** planning (start), daily async standup, review/demo + retro (end).
- **WIP limit:** an agent works one task to Done before pulling the next (single-piece flow).

## Estimation reference
| Points | Means |
|---|---|
| 1 | Trivial, well-understood, < ½ day, no unknowns |
| 2 | Small, one component, clear tests |
| 3 | Moderate, one service, a few edge cases |
| 5 | A full vertical story across layers |
| 8 | Large or with real unknowns — consider splitting |
| 13 | Too big — must be split before it's Ready |

## Sprint 1 — Foundations (Release R0)
Goal: walking skeleton + auth. Everything else builds on this.
- F00 stories: gateway routing, `/healthz` + `/readyz`, structured logging + trace IDs,
  idempotency middleware, events package, compose stack with Postgres/Redis/NATS/stubs.
- F01 stories: request OTP, verify OTP → JWT, refresh/rotate, logout.
- Definition of demo: `docker compose up` healthy; client logs in; trace spans gateway→auth.

## Sprint 2 — Drivers on the map (Release R1, part 1)
Goal: a driver can go online and be found.
- F02: rider/driver profile CRUD, vehicle.
- F04: driver online/offline, location ping ingestion.
- F05: nearby-driver query (Redis geo) with ETA via maps-stub.

## Sprint 3 — Match & trip (Release R1, part 2)
Goal: the central slice works end to end.
- F11: upfront quote (no surge).
- F03 + F06: request a ride, offer protocol.
- F07: trip state machine + driver actions.
- F10: live tracking stream. F09: cancellation rules.
- Definition of demo: rider→match→ride→completed with live tracking on both apps.

## Sprint 4 — Money (Release R2)
Goal: charge correctly, exactly once.
- F14: payment methods. F15: authorize/capture. F16: refunds & cancel fees.
- F12 + F13: surge + final-fare reconciliation. F17: ledger + payouts.

## Sprint 5 — Trust & comms (Release R3)
- F18: ratings & reputation. F19: notifications. F08: driver document verification.

## Working agreement
- Contract-first then test-first (see `AGENTS.md`). No implementation before a failing test.
- A task is pulled only if it meets the Definition of Ready (`AGENTS.md`).
- A task is closed only if it meets the Definition of Done (`04-definition-of-done.md`).
- Trunk-based-ish: short-lived branches, small PRs, conventional commits.
- Architectural decisions get an ADR; product-scope questions get raised on the story file.

## Velocity
Unknown until Sprint 1 completes. After each sprint, record completed points in the retro;
use the trailing average to forecast, not to commit beyond what's Ready.
