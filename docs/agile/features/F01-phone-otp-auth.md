# F01 — Phone + OTP Authentication

- **Epic:** E1 Identity & Onboarding · **Release:** R0 · **Services:** auth-service
## Description
Passwordless login via phone number and a one-time code. Issues a short-lived access JWT
and a rotating, revocable refresh token. First successful login provisions a profile (event).

## User stories
- US-008 — Request an OTP for a phone number
- US-009 — Verify an OTP and receive access + refresh tokens
- US-010 — Refresh an access token (rotating refresh)
- US-011 — Log out / revoke a session
- US-012 — Rate-limit and expire OTP challenges

## Feature acceptance criteria
- A valid phone receives an OTP (via SMS stub); the code expires after N minutes and M attempts.
- Correct OTP returns a signed access JWT (role claim) + refresh token; wrong/expired is rejected.
- Refresh rotates the token and invalidates the old one; logout revokes the session.
- Brute-forcing OTP is rate-limited.

## Out of scope
Social login, password login, MFA beyond OTP, account recovery flows.
