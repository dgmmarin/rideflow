# ADR-002: Go for all backend services

- **Status:** Accepted
- **Date:** 2026-06-05
- **Context:** We need low-latency concurrency for the dispatch loop, small/fast container
  images, and a language that's easy to test and to operate across many small services.
- **Decision:** Use Go for every backend service. Hexagonal layout, `pgx`+`sqlc`, gRPC internally,
  stdlib testing + testcontainers.
- **Consequences:**
  - (+) Goroutines/channels model the offer protocol naturally; tiny static binaries → small images.
  - (+) One language across services lowers context-switching for agents and shared tooling/skills.
  - (−) More boilerplate than some ecosystems; mitigated with codegen (`sqlc`, protobuf, OpenAPI).
- **Alternatives:** Node/TS (great DX, weaker for CPU/concurrency-bound matching), Rust (max
  performance, slower iteration for this team/agent setup), Java/Kotlin (heavier images, slower start).
