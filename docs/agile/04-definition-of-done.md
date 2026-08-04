# 04 — Definition of Ready & Definition of Done

These are the gates a task passes through. They are checklists an agent verifies, not
suggestions. They keep "done" meaning the same thing for everyone.

## Definition of Ready (before a task can be pulled)
A task is **Ready** when all are true:
- [ ] It traces to a user story with **testable acceptance criteria**.
- [ ] The **contract exists**: the relevant endpoint is in `api/openapi/` (or proto for
      internal calls), agreed and merged.
- [ ] Its **dependencies are merged** (the task's "Depends on" list is clear).
- [ ] The **skill** to apply is identified (`skills/…`).
- [ ] It is **small enough** for roughly one TDD cycle (split if not).

If any box is unchecked, the task stays blocked. Say which box failed and pick another task.

## Definition of Done (before a task is closed)
A task is **Done** when all are true:

### Tests
- [ ] A test was written **before** the implementation and initially **failed (RED)**.
- [ ] All new and existing unit tests pass.
- [ ] If an API changed: **contract tests** against the OpenAPI spec pass; generated
      types/clients regenerated and committed.
- [ ] If it touches money or trip state: the relevant **invariant tests** pass
      (ledger balances; only-legal state transitions; idempotent replay).

### Code quality
- [ ] `gofmt`/`goimports` clean; `go vet` and the linter pass with no new warnings.
- [ ] No new global mutable state; dependencies point inward; errors wrapped with `%w`.
- [ ] Public behavior documented where non-obvious; no commented-out dead code.

### Runs in Docker
- [ ] The service builds its image and `docker compose up` brings it to **healthy**
      (`/healthz` + `/readyz` green).
- [ ] A smoke check of the touched endpoint/flow passes against the running stack.

### Observability
- [ ] New endpoints/consumers emit structured logs with a trace id and RED metrics.
- [ ] Errors are logged with enough context to debug without a repro.

### Process
- [ ] The task checkbox is ticked in its task file and reflected in `05-backlog.md`.
- [ ] One or more **conventional commits** reference the story id
      (e.g. `feat(trip): complete trip captures final fare (US-035)`).
- [ ] Any decision worth keeping is captured (ADR for architectural, a note on the story
      for product scope).

## Definition of Done — Feature level
A **feature** is Done when all its stories are Done, the feature's end-to-end happy path
has an integration test that passes against the compose stack, and it can be **demoed**
on its own.
