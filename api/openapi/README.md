# OpenAPI Contracts (source of truth for the edge)

These OpenAPI 3.1 documents define every public REST endpoint a mobile client touches.
They are **the contract**: Go server stubs and the Dart client are generated from them,
and contract tests assert the implementation matches. Change the spec first, regenerate,
then implement — see `skills/openapi-contract` and `AGENTS.md`.

| File | Service | Covers |
|---|---|---|
| `common.yaml` | shared | reusable schemas (Money, Error, Location, headers) |
| `auth-service.yaml` | auth | OTP request/verify, refresh, logout |
| `trip-service.yaml` | trip | quote→trip, lifecycle actions, cancel |
| `pricing-service.yaml` | pricing | quote estimate |
| `payment-service.yaml` | payment | payment methods, charge status |

Internal service-to-service calls use protobuf/gRPC (not here); those `.proto` files live
beside each service once code exists. The remaining services (user, rating, notification)
follow the same conventions and are added as their epics begin.

## Conventions
- Versioned base path `/v1`. JSON only. UTC ISO-8601 timestamps.
- Money is `{ "amount_minor": int, "currency": "USD" }` — never a float.
- All mutating endpoints accept an `Idempotency-Key` header.
- Errors use the shared `Error` schema with a stable machine `code`.
- Auth via `bearerAuth` (JWT) unless explicitly public (OTP endpoints).
