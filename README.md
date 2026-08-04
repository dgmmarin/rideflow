# RideFlow — an Uber-style ride-hailing platform

RideFlow is a reference implementation of a multi-sided ride-hailing marketplace
(riders ↔ drivers) built as a set of Go microservices behind an API gateway, with
a Flutter mobile client for both rider and driver apps. Everything runs in Docker.

This repository is structured so that **autonomous development agents** can pick up
work directly: the architecture is documented, the backlog is decomposed into
features → user stories → tasks, the API contracts are defined in OpenAPI, and the
working agreement (TDD, definition of done) is encoded in `/skills` and `AGENTS.md`.

## How to read this repo

| You want to… | Go to |
|---|---|
| Understand the product and scope | `docs/agile/00-product-vision.md` |
| Understand the system design | `docs/architecture/00-overview.md` |
| See the work to be done | `docs/agile/05-backlog.md` |
| See the API contracts | `api/openapi/` |
| Understand how the dev agent should work | `AGENTS.md` |
| Find the reusable skills agents apply | `skills/` |

## Repository layout

```
rideflow/
├── README.md                 ← you are here
├── AGENTS.md                 ← how development agents operate (TDD loop, conventions)
├── skills/                   ← reusable capability packs the agents load on demand
│   ├── go-tdd-backend/
│   ├── flutter-frontend/
│   ├── docker-ops/
│   └── openapi-contract/
├── docs/
│   ├── architecture/         ← C4 views, service catalog, data model, ADRs, NFRs
│   └── agile/                ← vision, roadmap, epics, features, stories, tasks
├── api/openapi/              ← per-service OpenAPI 3.1 contracts (source of truth)
└── docker/                   ← compose files + per-service Dockerfile templates
```

## The marketplace at a glance

RideFlow connects **riders** who request trips with **drivers** who fulfil them.
The platform owns identity, real-time location, matching, pricing, the trip
lifecycle, payments, and ratings. The high-value, hard parts are: (1) low-latency
driver matching over live geospatial data, (2) a correct trip state machine, and
(3) money movement that is idempotent and auditable. The architecture and backlog
are organized around getting those three right.

## Tech stack (summary)

- **Backend:** Go 1.22+, one module per service, gRPC service-to-service, REST/JSON at the edge.
- **API contracts:** OpenAPI 3.1 (edge) + protobuf (internal). Contract-first.
- **Frontend:** Flutter (Dart), one codebase with rider and driver flavors.
- **Data:** PostgreSQL + PostGIS (transactional + geo), Redis (hot driver locations, matching), Kafka/NATS (events).
- **Infra:** Docker + docker-compose for local; the same images promote to k8s later.
- **Testing:** TDD throughout — table-driven unit tests in Go, contract tests against OpenAPI, widget/integration tests in Flutter.

See `docs/architecture/04-tech-stack.md` for the rationale and `docs/architecture/adr/` for the decisions.
