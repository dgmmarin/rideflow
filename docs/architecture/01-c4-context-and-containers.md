# 01 — C4: Context & Container Views

These are the two C4 levels that matter most for onboarding. Component-level detail
lives inside each service's own README once code exists. Diagrams are Mermaid so they
render in most viewers and stay in version control as text.

## Level 1 — System Context

Who uses RideFlow and what it depends on.

```mermaid
flowchart TB
    rider([Rider<br/>person]) -->|requests trips, pays| sys
    driver([Driver<br/>person]) -->|accepts trips, gets paid| sys
    admin([Ops / Support<br/>person]) -->|monitors, intervenes| sys

    sys[[RideFlow Platform]]

    sys -->|charges cards, payouts| psp[(Payment Provider<br/>Stripe-like)]
    sys -->|routes, ETAs, geocoding| maps[(Maps Provider)]
    sys -->|push notifications| push[(APNs / FCM)]
    sys -->|SMS OTP| sms[(SMS Gateway)]
```

## Level 2 — Containers

The deployable units. Everything inside the dashed box is in this repo and runs via
`docker compose`.

```mermaid
flowchart TB
    subgraph clients[Client apps - Flutter]
        riderApp[Rider App]
        driverApp[Driver App]
    end

    subgraph platform[RideFlow Platform - Docker]
        gw[api-gateway<br/>Go / REST + WS]

        auth[auth-service<br/>Go]
        user[user-service<br/>Go]
        loc[location-service<br/>Go]
        match[matching-service<br/>Go]
        trip[trip-service<br/>Go]
        price[pricing-service<br/>Go]
        pay[payment-service<br/>Go]
        rate[rating-service<br/>Go]
        notif[notification-service<br/>Go]

        pg[(PostgreSQL<br/>+ PostGIS)]
        redis[(Redis<br/>geo + cache)]
        bus[(Kafka / NATS<br/>events)]
    end

    riderApp -->|HTTPS / WSS| gw
    driverApp -->|HTTPS / WSS| gw

    gw -->|gRPC| auth
    gw -->|gRPC| user
    gw -->|gRPC| trip
    gw -->|gRPC| loc

    trip -->|gRPC quote| price
    trip -->|gRPC find driver| match
    match -->|gRPC nearby| loc

    auth --> pg
    user --> pg
    trip --> pg
    price --> pg
    pay --> pg
    rate --> pg
    loc --> redis

    trip -->|publishes| bus
    pay -->|consumes / publishes| bus
    rate -->|consumes| bus
    notif -->|consumes| bus
    match -->|consumes / publishes| bus
```

## Reading the picture

- **One front door.** Clients never address services directly; the gateway is the only
  thing exposed. This keeps client config trivial and lets us evolve internals freely.
- **Two transports, on purpose.** Solid gRPC arrows are synchronous calls on a request's
  critical path. The `bus` is for fan-out of facts ("a trip completed") to anyone who
  cares, without the trip path waiting on them.
- **Polyglot persistence.** Postgres/PostGIS is the durable system of record. Redis is a
  fast, disposable view of *where drivers are right now*. Losing Redis loses no money,
  only freshness — that property shaped the design.
- **The trip-service is the orchestrator** of the core flow but does not own pricing or
  matching logic; it asks the services that do. This keeps the state machine readable.

## What an agent should take from this

When a task says "service X calls service Y," check here whether that call should be
**gRPC** (it's on the user's critical path and needs an answer now) or an **event**
(it's a reaction that can happen slightly later). Getting that boundary right is most
of what keeps the system responsive under load.
