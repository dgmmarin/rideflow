# F08 — Driver Document Upload & Verification

- **Epic:** E1 · **Release:** R3 · **Services:** user-service
## Description
Drivers upload license/insurance documents; an ops reviewer approves or rejects; approval
emits `DriverApproved` which gates matching eligibility.

## User stories
- US-039 — Driver uploads a document (stored via signed URL; stub locally)
- US-040 — Ops reviews and approves/rejects a document
- US-041 — All required docs approved → driver becomes `approved` (emits DriverApproved)
- US-042 — Suspended/expired docs → driver becomes ineligible (emits DriverSuspended)

## Feature acceptance criteria
- A driver cannot be matched until required documents are approved.
- Approval/suspension propagates to matching via events.

## Out of scope
Automated/ML document verification, background checks integration.
