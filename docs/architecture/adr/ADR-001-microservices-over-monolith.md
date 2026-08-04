# ADR-001: Microservices over a modular monolith

- **Status:** Accepted
- **Date:** 2026-06-05
- **Context:** RideFlow has subsystems with very different scaling and change profiles:
  matching/location are latency-critical and scale with live demand; payments are
  throughput-modest but correctness-critical and change cautiously; profiles change rarely.
- **Decision:** Build as independently deployable microservices, each owning its data, with
  gRPC for synchronous calls and an event bus for reactions. A single API gateway is the edge.
- **Consequences:**
  - (+) Matching can scale and deploy independently of payments; blast radius of a change is small.
  - (+) Clear ownership boundaries map onto the epics and onto separate dev-agent workstreams.
  - (−) Operational and local-dev complexity is higher; mitigated by `docker compose` + stubs.
  - (−) Distributed-systems concerns (idempotency, retries, tracing) become mandatory — addressed
    as first-class foundational stories (epic E2), not afterthoughts.
- **Alternatives considered:** A modular monolith (simpler ops, but couples scaling and risks a
  big-ball-of-mud as teams/agents work in parallel). Revisit if operational cost outweighs benefit.
