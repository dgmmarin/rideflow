---
name: openapi-contract
description: >-
  Define and evolve RideFlow's API contracts BEFORE any code. Use this skill for
  ANY task that adds or changes an HTTP endpoint, request/response schema, error
  shape, or shared model — it is the FIRST skill loaded on such tasks, ahead of
  go-tdd-backend or flutter-frontend. It carries the spec layout under
  api/openapi/, the shared-schema conventions (Money, Location, Error,
  Idempotency-Key, bearerAuth), how to validate the spec, and how to generate the
  Go server types and Dart client so both sides implement the same contract. Load
  it whenever a task touches the surface area between client and server.
---

# OpenAPI contract

The contract is the agreement between Flutter and Go. It changes first; code on
both sides follows the generated types. A handler that ships before its spec is a
bug.

## Layout

```
api/openapi/
  README.md             # conventions (read it once)
  common.yaml           # shared: Money, Location, ProductType, Error,
                        #         IdempotencyKey param, securitySchemes, responses
  auth-service.yaml
  trip-service.yaml
  pricing-service.yaml
  payment-service.yaml
  ...                   # one spec per service surface
```

Per-service specs `$ref` into `common.yaml` for anything shared. Don't redefine
`Money` or `Error` locally — reference the canonical one.

## The workflow (contract-first)

1. **Locate the surface.** Find the service spec the endpoint belongs to.
2. **Write the schema and path.** Request body, responses (including the error
   responses from `common.yaml`), and security. Reuse shared components.
3. **Validate** before anything downstream (see below). A spec that doesn't parse
   blocks every task that depends on it.
4. **Generate types.** Go server interfaces/models and the Dart client both come
   from this file.
5. **Hand off.** Now the implementer loads `go-tdd-backend` and writes the failing
   handler test against the generated types; the app side regenerates its client.

## Conventions (enforced)

- Base path `/v1`. Version in the path, not a header.
- **Money** is the shared object `{amount:int64 minor units, currency:ISO-4217}` —
  never a number/float. Reference `common.yaml#/components/schemas/Money`.
- Every **mutating** operation declares the `Idempotency-Key` header parameter
  (`common.yaml#/components/parameters/IdempotencyKey`) and documents replay
  behavior.
- Errors use the single `Error` schema (type/title/detail/code). Wire the standard
  `400/401/403/404/409/422/500` responses from `common.yaml`.
- Auth is `bearerAuth` (JWT) unless the path is explicitly public (e.g. OTP
  request).
- Names: `camelCase` properties, `PascalCase` schemas, `kebab-case` files.
- Additive changes are safe; breaking a field means a new path version, never a
  silent type change.

## Validate

```bash
# parse + structural lint
python -m pip install openapi-spec-validator >/dev/null 2>&1
python - <<'PY'
import sys, yaml
from openapi_spec_validator import validate
for f in ["common","auth-service","trip-service","pricing-service","payment-service"]:
    p=f"api/openapi/{f}.yaml"
    try:
        validate(yaml.safe_load(open(p)))
        print("ok", p)
    except Exception as e:
        print("FAIL", p, e); sys.exit(1)
PY
```

`common.yaml` is a components library (it has no own paths); validate it for YAML
+ schema correctness, validate the service specs as full documents.

## Generate

- **Go server types**: `oapi-codegen` → models + chi server interface. The handler
  implements the generated interface; you cannot drift from the contract without
  the compiler noticing.
- **Dart client**: `openapi-generator` (dart-dio) into `app/lib/api/`. Treat it as
  generated — never hand-edit; wrap it in a feature repository.

Regenerate whenever the spec changes; commit the spec change and the regenerated
code together.

## Done

Spec validates, both client and server types regenerate cleanly, the change is
additive or properly versioned, and it's a conventional commit referencing the
story (e.g. `feat(contract): add /quotes (US-017)`).
