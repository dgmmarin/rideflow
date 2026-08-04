# 00 — Product Vision

## Vision statement
> For **riders** who need a ride now and **drivers** who want flexible earnings,
> RideFlow is an on-demand ride-hailing platform that matches them in seconds, prices
> trips transparently, and handles payment automatically — so a trip is request → ride →
> done, with trust on both sides.

## The problem
Getting from A to B on demand requires solving a real-time, two-sided matching problem
under uncertainty: riders want a nearby driver fast and a price they trust; drivers want
steady, fairly distributed requests and reliable payment. Doing this well means low-latency
dispatch, a trip flow that survives bad connectivity, and money that's always correct.

## Target users
- **Rider:** wants to request a ride, see an upfront price and ETA, watch the driver
  approach, ride, and pay without friction. Cares about speed, price clarity, safety.
- **Driver:** wants to go online, receive nearby requests, navigate, and get paid
  promptly. Cares about earnings visibility, fair dispatch, low idle time.
- **Ops/Support (secondary):** needs to monitor trips, resolve disputes, issue refunds,
  verify drivers.

## What success looks like (product outcomes, not features)
- A rider can go from "open app" to "matched with a driver" in under ~5 seconds when
  supply exists, with a price shown before they commit.
- A trip completes and charges correctly **every time**, even on flaky networks.
- A driver online in a covered area receives relevant requests with minimal idle time.
- Both parties can rate each other; reputation is visible and affects matching eligibility.

## Scope — MVP vs later
**In MVP (build first):**
- Phone+OTP auth; rider and driver profiles; driver document upload + manual approval.
- Driver online/offline + live location.
- Request a ride (one product type), upfront quote, automatic matching with offer/decline.
- Full trip lifecycle with live tracking and cancellation rules.
- Card payment: pre-auth at start, capture at completion; basic ledger.
- Two-way ratings. Push notifications for key trip events.

**Explicitly later (not now):**
- Multiple product tiers beyond a basic split, scheduled rides, pooling/shared trips,
  in-app chat, promotions/coupons, driver incentives, multi-region/multi-currency,
  fraud scoring, web rider app, advanced surge ML.

Keeping MVP this tight is deliberate: it forces the three hard problems (matching, trip
correctness, money) to be solved properly before breadth is added.

## Guiding principles
1. **Correctness of money and trip state beats feature count.**
2. **Contract-first:** the OpenAPI/proto contracts are agreed before code.
3. **Test-first:** behavior is pinned by a failing test before it's implemented.
4. **Thin vertical slices:** each feature is shippable on its own and demoable end-to-end.

## Non-goals
RideFlow is not (for now) a logistics/delivery platform, not a fleet-management product,
and not multi-region. These would change core assumptions and are out of scope.
