# US-009 — Verify OTP and receive tokens

- **Epic:** E1 · **Feature:** F01 · **Service:** auth-service · **Points:** 3
- **Depends on:** US-008 (request OTP), F00 foundations · **Skill:** go-tdd-backend, openapi-contract

## Story
As a **user**, I want to submit the code I received so that I'm logged in with tokens
my app can use.

## Acceptance criteria
```gherkin
Scenario: Correct code returns tokens
  Given an active OTP challenge for "+15551230000" with code "482913"
  When I POST /v1/auth/verify with that phone and code
  Then I receive 200 with an access JWT and a refresh token
  And the JWT contains a subject and a role claim
  And the OTP challenge is consumed

Scenario: Wrong code is rejected and counts an attempt
  Given an active OTP challenge with 0 prior attempts
  When I verify with an incorrect code
  Then I receive 401
  And the challenge's attempt count is incremented

Scenario: Expired or exhausted challenge is rejected
  Given an OTP challenge that is expired or has reached max attempts
  When I verify with any code
  Then I receive 410 (gone) and no tokens are issued
```

## Tasks
- [ ] Add `POST /v1/auth/verify` to `api/openapi/auth-service.yaml`; regen types. *(openapi-contract)*
- [ ] RED: domain test `VerifyChallenge` — correct/incorrect/expired/exhausted (table-driven).
- [ ] GREEN: implement `VerifyChallenge` pure domain logic + attempt accounting.
- [ ] RED: token test — issued JWT has subject+role and expected TTL; refresh token persisted.
- [ ] GREEN: implement token issuance + refresh persistence.
- [ ] RED: handler/integration test (testcontainers Postgres) for the three scenarios.
- [ ] GREEN: wire handler → domain → repo; map errors to 200/401/410.
- [ ] On first-ever verify, emit `UserRegistered` (user-service provisions profile).
- [ ] DoD: vet/lint/format, compose healthy, contract test green, conventional commit.
