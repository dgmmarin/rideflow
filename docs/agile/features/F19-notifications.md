# F19 — Push / SMS Notifications

- **Epic:** E7 · **Release:** R3 · **Services:** notification-service
## Description
Turn trip and payment events into timely messages (push via APNs/FCM stub, SMS for OTP).
A pure event consumer — no client-facing API.

## User stories
- US-077 — Register a device token for push
- US-078 — Notify rider when matched, when driver arriving, when completed
- US-079 — Notify driver of a new offer
- US-080 — Notification sends are idempotent per (event, recipient)

## Feature acceptance criteria
- Each subscribed event produces exactly one notification per recipient (idempotent).
- A failed provider send is retried with backoff and logged.
- No notification is sent for events the recipient isn't a party to.

## Out of scope
In-app inbox, marketing campaigns, user notification preferences UI.
