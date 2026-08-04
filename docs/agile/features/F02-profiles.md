# F02 — Rider & Driver Profiles

- **Epic:** E1 · **Release:** R1 · **Services:** user-service
## Description
Profile data for riders and drivers, plus driver vehicles. Auth lives elsewhere; this is
who the user is and what they drive.

## User stories
- US-013 — View and edit my profile (`/v1/me`)
- US-014 — Register as a driver (creates driver profile in `pending`)
- US-015 — Add/edit a vehicle with a product type
- US-016 — Read a driver's public profile (rating, vehicle) for trip display

## Feature acceptance criteria
- A new login has a minimal profile; the user can set name and details.
- A driver profile starts `pending` and only becomes eligible to match when `approved` (F08).
- A vehicle has a plate and a product type used by matching/pricing.

## Out of scope
Document verification (F08), payout bank details (F17).
