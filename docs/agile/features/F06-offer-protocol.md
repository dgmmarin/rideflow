# F06 — Offer Protocol (offer → accept/decline/timeout → next)

- **Epic:** E3 · **Release:** R1 · **Services:** matching-service
## Description
Given ranked candidates, offer the trip to the best driver, wait N seconds; on decline or
timeout, offer the next; stop on accept or when candidates are exhausted. State for in-flight
offers lives in Redis with TTL. This is the latency-critical concurrency core (good fit for Go).

## User stories
- US-030 — Offer the trip to the top candidate with an N-second deadline
- US-031 — Driver accepts → emit TripMatched, cancel other offers
- US-032 — Driver declines or times out → offer next candidate
- US-033 — Candidates exhausted → emit NoDriversAvailable

## Feature acceptance criteria
- Exactly one driver can win an offer (no double-assignment under concurrency — proven by test).
- A timeout advances to the next candidate without manual intervention.
- The protocol is bounded (max candidates / max total time) and always terminates.

## Out of scope
Driver-side incentives, batching multiple requests to one driver.
