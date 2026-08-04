# 03 — Data Model & State Machines

Each service owns its tables. Below are the core entities per service, the key
relationships, and the two state machines that the system's correctness hinges on:
the **trip lifecycle** and the **payment lifecycle**.

## Core entities (per owning service)

```mermaid
erDiagram
    PROFILE ||--o| DRIVER_PROFILE : "may be"
    DRIVER_PROFILE ||--o{ VEHICLE : owns
    DRIVER_PROFILE ||--o{ DOCUMENT : has
    PROFILE ||--o{ PAYMENT_METHOD : has
    PROFILE ||--o{ TRIP : "requests (rider)"
    DRIVER_PROFILE ||--o{ TRIP : "fulfils (driver)"
    TRIP ||--|{ TRIP_EVENT : "logs"
    TRIP ||--o| CHARGE : "billed by"
    TRIP ||--o{ RATING : "rated by both"
    CHARGE ||--|{ LEDGER_ENTRY : "double-entry"

    PROFILE {
        uuid id PK
        string display_name
        string phone
        string role "rider|driver|both"
        timestamptz created_at
    }
    DRIVER_PROFILE {
        uuid profile_id PK
        string status "pending|approved|suspended"
        numeric rating_avg
    }
    VEHICLE {
        uuid id PK
        uuid driver_id FK
        string plate
        string product_type "economy|comfort|xl"
    }
    TRIP {
        uuid id PK
        uuid rider_id FK
        uuid driver_id FK
        string state
        geography pickup
        geography dropoff
        int fare_minor
        string currency
        timestamptz requested_at
    }
    TRIP_EVENT {
        uuid id PK
        uuid trip_id FK
        string type
        jsonb payload
        timestamptz at
    }
    CHARGE {
        uuid id PK
        uuid trip_id FK
        int amount_minor
        string state
        string idempotency_key
    }
    LEDGER_ENTRY {
        uuid id PK
        uuid charge_id FK
        string account
        int debit_minor
        int credit_minor
    }
    RATING {
        uuid id PK
        uuid trip_id FK
        uuid rater_id
        int stars
    }
    PAYMENT_METHOD {
        uuid id PK
        uuid profile_id FK
        string psp_token
        string brand_last4
    }
    DOCUMENT {
        uuid id PK
        uuid driver_id FK
        string kind
        string verification_state
    }
```

Note: `geography` columns require **PostGIS**. `pickup`/`dropoff` are points; matching
queries use a GiST index on them. Live driver positions are NOT here — they live in
Redis (location-service) because they change every few seconds and need no durability.

## Trip state machine (owned by trip-service)

This is the heart of the system. The domain layer must reject any transition not drawn here.

```mermaid
stateDiagram-v2
    [*] --> REQUESTED: rider requests
    REQUESTED --> MATCHING: quote accepted
    MATCHING --> MATCHED: driver offered & accepted
    MATCHING --> NO_DRIVERS: no one available
    NO_DRIVERS --> [*]
    MATCHED --> ARRIVING: driver en route to pickup
    ARRIVING --> IN_PROGRESS: driver started trip
    IN_PROGRESS --> COMPLETED: driver ended trip
    COMPLETED --> [*]

    REQUESTED --> CANCELLED: rider cancels (free)
    MATCHING --> CANCELLED: rider cancels (free)
    MATCHED --> CANCELLED: rider/driver cancels (may fee)
    ARRIVING --> CANCELLED: rider/driver cancels (may fee)
    CANCELLED --> [*]
```

Rules the implementation must enforce (these become unit tests):
- Every transition is recorded as an append-only `TRIP_EVENT`; current `state` is a
  cached projection of that log.
- `COMPLETED` requires a final fare from pricing-service before emitting `TripCompleted`.
- Cancellation fee eligibility depends on the *from* state and who cancelled — encode as a
  pure function `cancellationFee(fromState, actor, elapsed) -> Money`.
- Transitions are idempotent: replaying the same event does not double-advance.

## Payment state machine (owned by payment-service)

```mermaid
stateDiagram-v2
    [*] --> AUTHORIZED: pre-auth at trip start
    AUTHORIZED --> CAPTURED: TripCompleted, capture final fare
    AUTHORIZED --> VOIDED: TripCancelled (no fee)
    AUTHORIZED --> PARTIALLY_CAPTURED: TripCancelled with fee
    CAPTURED --> REFUNDED: support refund
    CAPTURED --> [*]
    VOIDED --> [*]
    PARTIALLY_CAPTURED --> [*]
    REFUNDED --> [*]
```

Every state change writes balanced `LEDGER_ENTRY` rows (sum of debits == sum of credits).
External PSP calls are idempotent on `idempotency_key = hash(trip_id, intent)` so a retry
never charges twice. This is the single most important correctness property in the system —
see `06-non-functional-requirements.md` and `adr/ADR-004-idempotent-payments.md`.

## Migrations

Forward-only SQL migrations live per service (`<service>/migrations/NNN_*.sql`), applied on
boot in dev. Agents add a new numbered migration; they never edit a committed one.
