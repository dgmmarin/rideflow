# AGENTS.md — how development agents work on RideFlow

This file is the contract between the planning artifacts in this repo and any agent
(or human) that writes code. Read it fully before touching a task. It defines the
loop you follow, the order you do things in, and what "done" means.

## Your prime directive: contract-first, test-first

You never write implementation code before there is (a) an agreed contract and
(b) a failing test that pins the behavior. Code exists to make a red test green.
If a task seems to require behavior that no test or contract describes, stop and
write the test/contract first (or flag the gap), then proceed.

## Where work comes from

Work is already decomposed for you:

- **Epics** (`docs/agile/02-epics.md`) — large outcomes.
- **Features** (`docs/agile/features/`) — shippable slices of an epic.
- **User stories** (`docs/agile/user-stories/`) — `As a … I want … so that …` with acceptance criteria.
- **Tasks** (`docs/agile/tasks/`) — the concrete engineering steps for a story, sized for one TDD cycle each.

Pick the next unblocked task from `docs/agile/05-backlog.md`. Each task names the
story it serves, the service it touches, and the skill to load.

## The TDD loop (do this for every task)

```
1. UNDERSTAND   Read the task, its parent story's acceptance criteria, and the
                relevant OpenAPI/proto contract in api/openapi/.
2. RED          Write the smallest failing test that expresses one acceptance
                criterion. Run it. Confirm it fails for the right reason.
3. GREEN        Write the minimum code to pass. Run the test. Confirm green.
4. REFACTOR     Clean up names, extract functions, remove duplication. Tests stay green.
5. CONTRACT     If the task changed an API, regenerate types/clients from OpenAPI
                and run contract tests. The spec is the source of truth, not the code.
6. INTEGRATE    Run the service's full test suite + `docker compose` smoke check.
7. DONE         Verify against the Definition of Done (docs/agile/04-definition-of-done.md),
                update the task checkbox, and write a conventional commit.
```

Never skip RED. A test that has never failed proves nothing.

## Which skill to load when

Load the matching skill from `skills/` at the start of a task — it carries the
conventions, file layout, and commands so you don't reinvent them:

| Task touches… | Load skill |
|---|---|
| Go service logic, handlers, repos | `skills/go-tdd-backend` |
| Flutter rider/driver UI or state | `skills/flutter-frontend` |
| Dockerfiles, compose, local infra | `skills/docker-ops` |
| Adding/changing an API endpoint | `skills/openapi-contract` (first), then the impl skill |

A task that adds an endpoint is **two skills in order**: update the contract with
`openapi-contract`, then implement with `go-tdd-backend`. The contract change and
its generated types land before the handler.

## Conventions (enforced, not optional)

- **Branch:** `feat/<service>/<story-id>-<slug>`, e.g. `feat/trip/US-031-accept-offer`.
- **Commits:** Conventional Commits — `feat(trip): accept driver offer (US-031)`.
- **One module per service**, no shared mutable global state, dependencies point inward (domain has no framework imports).
- **Errors are values**; wrap with `%w`; never `panic` for expected conditions.
- **Money** is integer minor units (cents) + currency code, never floats.
- **Time** is UTC everywhere; the client localizes.
- **IDs** are UUIDv7 (sortable) generated server-side.
- **Migrations** are forward-only, checked in, applied by the service on boot in dev.

## Definition of Ready (before you start a task)

A task is ready when: its acceptance criteria are testable, its contract exists in
`api/openapi/`, its dependencies are merged, and the skill it needs is identified.
If any are missing, the task stays blocked — say so and pick another.

## Definition of Done

See `docs/agile/04-definition-of-done.md`. Summary: tests written and green,
contract tests pass, lint/vet/format clean, `docker compose up` boots the service
healthy, docs/checkboxes updated, conventional commit pushed.

## When you're unsure

Prefer the smallest reversible step. Encode the decision as an ADR
(`docs/architecture/adr/`) if it's architectural, or as a question on the story
file if it's product scope. Do not silently invent product behavior.
