# 02 — Epics

Epics are large outcomes. Each lists the features that deliver it (feature files live in
`features/`) and the services it touches. IDs are stable references used across the backlog.

---

## E1 — Identity & Onboarding
**Outcome:** people can sign up, log in, and (for drivers) get approved to drive.
**Services:** auth-service, user-service.
**Features:**
- F01 — Phone + OTP authentication
- F02 — Rider & driver profiles
- F08 — Driver document upload & verification

## E2 — Platform Foundations
**Outcome:** the cross-cutting machinery every service relies on exists once and is reused.
**Services:** api-gateway + shared packages.
**Features:**
- F00 — Walking skeleton (gateway, health, logging, tracing, idempotency, events pkg, compose)
> Built first; nearly every other story depends on it. Detailed in `features/F00-platform-foundations.md`.

## E3 — Matching & Dispatch
**Outcome:** an available driver is found and offered a nearby request within seconds.
**Services:** location-service, matching-service.
**Features:**
- F04 — Driver online/offline & live location
- F05 — Nearby-driver geospatial query
- F06 — Offer protocol (offer → accept/decline/timeout → next)

## E4 — Trip Lifecycle
**Outcome:** a trip moves correctly from request to completion (or cancellation) with live tracking.
**Services:** trip-service (+ gateway WS).
**Features:**
- F03 — Request a ride & match (the central vertical slice)
- F07 — Trip state machine & driver actions (accept/arrive/start/complete)
- F09 — Cancellation rules & fees
- F10 — Live trip tracking stream

## E5 — Pricing & Surge
**Outcome:** transparent, deterministic fares including demand-based surge.
**Services:** pricing-service.
**Features:**
- F11 — Upfront quote (distance/time/product)
- F12 — Surge multiplier by area
- F13 — Final-fare reconciliation

## E6 — Payments & Payouts
**Outcome:** money moves exactly once, with an auditable ledger.
**Services:** payment-service.
**Features:**
- F14 — Payment methods (tokenized cards)
- F15 — Authorize at start / capture at completion
- F16 — Refunds & cancellation charges
- F17 — Driver payouts & ledger

## E7 — Trust, Safety & Comms
**Outcome:** both sides build reputation; users are kept informed.
**Services:** rating-service, notification-service.
**Features:**
- F18 — Two-way ratings & reputation
- F19 — Push/SMS notifications for trip events

---

## Epic → release map (see `01-roadmap.md`)
| Release | Epics (in whole or part) |
|---|---|
| R0 | E2 (all), E1 (auth + minimal profile) |
| R1 | E3 (all), E4 (all), E5 (quote) |
| R2 | E6 (all), E5 (surge + reconciliation) |
| R3 | E7 (all), E1 (full onboarding) |
