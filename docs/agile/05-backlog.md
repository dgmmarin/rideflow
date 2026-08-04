# 05 — Product Backlog

The single ordered list of work. Agents pull the topmost **Ready** item whose
dependencies are merged. Status: ☐ todo · ◐ in progress · ☑ done. Points in `pts`.

Stories with a standalone file in `user-stories/` are linked; the rest are listed at the
elaboration level the backlog needs (an agent expands them to the story template on pull).

## Release R0 — Foundations
| ID | Story | Epic/Feat | Svc | pts | Status |
|---|---|---|---|---|---|
| US-001 | Gateway routes to a service | E2/F00 | gateway | 3 | ☑ |
| US-002 | `/healthz` + `/readyz` on every service | E2/F00 | all | 2 | ☑ |
| US-003 | Trace id propagated across gRPC + events | E2/F00 | shared | 3 | ☑ |
| US-004 | Structured JSON logs with trace id | E2/F00 | shared | 2 | ☑ |
| US-005 | Idempotency-Key middleware | E2/F00 | shared | 3 | ☑ |
| US-006 | events pkg: at-least-once + idempotent consumers | E2/F00 | shared | 5 | ☑ |
| US-007 | `docker compose up` healthy with stubs | E2/F00 | docker | 5 | ☑ |
| US-008 | Request an OTP | E1/F01 | auth | 2 | ☑ |
| [US-009](user-stories/US-009-verify-otp.md) | Verify OTP → tokens | E1/F01 | auth | 3 | ☑ |
| US-010 | Refresh access token (rotating) | E1/F01 | auth | 3 | ☑ |
| US-011 | Logout / revoke session | E1/F01 | auth | 2 | ☑ |
| US-012 | OTP rate-limit + expiry | E1/F01 | auth | 2 | ☑ |

## Release R1 — Match & Trip
| ID | Story | Epic/Feat | Svc | pts | Status |
|---|---|---|---|---|---|
| US-013 | View/edit my profile | E1/F02 | user | 2 | ☑ |
| US-014 | Register as a driver (pending) | E1/F02 | user | 3 | ☑ |
| US-015 | Add/edit a vehicle | E1/F02 | user | 2 | ☑ |
| US-016 | Read driver public profile | E1/F02 | user | 2 | ☑ |
| US-023 | Driver goes online | E3/F04 | location | 3 | ☑ |
| US-024 | Driver streams location pings | E3/F04 | location | 5 | ☑ |
| US-025 | Driver goes offline | E3/F04 | location | 2 | ☑ |
| US-026 | Stale positions expire | E3/F04 | location | 2 | ☑ |
| US-027 | Nearby drivers query | E3/F05 | location | 5 | ☑ |
| US-028 | Rank candidates by ETA | E3/F05 | location | 3 | ☑ |
| US-029 | Filter to eligible drivers | E3/F05 | location | 3 | ☑ |
| [US-017](user-stories/US-017-get-quote.md) | Rider gets a quote | E5/F11 | pricing | 3 | ☑ |
| US-051 | Quote TTL + reference at creation | E5/F11 | pricing | 2 | ☑ |
| US-052 | Fare rules per product | E5/F11 | pricing | 2 | ☑ |
| [US-018](user-stories/US-018-create-trip.md) | Create trip from quote | E4/F03 | trip | 5 | ☑ |
| US-019 | System asks matching to find driver | E4/F03 | trip | 3 | ☑ |
| US-030 | Offer to top candidate w/ deadline | E3/F06 | matching | 5 | ☑ |
| [US-020](user-stories/US-020-driver-accepts.md) | Driver accepts → MATCHED | E4/F03+F06 | matching/trip | 5 | ☑ |
| US-031 | Single-winner accept (concurrency) | E3/F06 | matching | 5 | ☑ |
| US-032 | Decline/timeout → next candidate | E3/F06 | matching | 3 | ☑ |
| US-033 | Candidates exhausted → NoDrivers | E3/F06 | matching | 2 | ☑ |
| US-021 | Rider told no driver available | E4/F03 | trip | 2 | ☑ |
| US-022 | Rider sees matched driver + ETA | E4/F03 | trip | 2 | ☑ |
| US-034 | Driver marks arriving | E4/F07 | trip | 2 | ☑ |
| US-035 | Driver starts trip | E4/F07 | trip | 2 | ☑ |
| [US-036](user-stories/US-036-complete-trip.md) | Driver completes (final fare) | E4/F07 | trip | 5 | ☑ |
| US-037 | Reject illegal transitions | E4/F07 | trip | 3 | ☑ |
| US-038 | State rebuilt from event log | E4/F07 | trip | 3 | ☑ |
| US-047 | Rider subscribes to trip stream | E4/F10 | gateway/trip | 5 | ☑ |
| US-048 | State-change events to both apps | E4/F10 | trip | 3 | ☑ |
| US-049 | Stream authorizes participants only | E4/F10 | gateway | 3 | ☑ |
| US-050 | Reconnect resumes with snapshot | E4/F10 | gateway | 3 | ☑ |
| US-043 | Rider cancels before match (free) | E4/F09 | trip | 2 | ☑ |
| US-044 | Cancel within grace (free) | E4/F09 | trip | 2 | ☑ |
| US-045 | Cancel after grace (fee) | E4/F09 | trip | 3 | ☑ |
| US-046 | Driver cancels | E4/F09 | trip | 2 | ☑ |

## Release R2 — Money
| ID | Story | Epic/Feat | Svc | pts | Status |
|---|---|---|---|---|---|
| US-060 | Add payment method (tokenized) | E6/F14 | payment | 3 | ☑ |
| US-061 | List payment methods | E6/F14 | payment | 1 | ☑ |
| US-062 | Default + remove method | E6/F14 | payment | 2 | ☑ |
| US-063 | Pre-authorize at trip start | E6/F15 | payment | 5 | ☑ |
| [US-064](user-stories/US-064-capture-exactly-once.md) | Capture exactly once | E6/F15 | payment | 8 | ☑ |
| US-065 | Balanced ledger entries | E6/F15 | payment | 5 | ☑ |
| US-066 | Failed capture → dead-letter + alert | E6/F15 | payment | 3 | ☑ |
| US-067 | Partial-capture cancellation fee | E6/F16 | payment | 3 | ☑ |
| US-068 | Support refund (idempotent) | E6/F16 | payment | 3 | ☑ |
| US-069 | Refund/charge ledger entries | E6/F16 | payment | 2 | ☑ |
| US-070 | Accrue driver earnings | E6/F17 | payment | 3 | ☑ |
| US-071 | Driver views balance | E6/F17 | payment | 2 | ☑ |
| US-072 | Payout batch (idempotent) | E6/F17 | payment | 5 | ☑ |
| US-054 | Surge multiplier from demand | E5/F12 | pricing | 5 | ☑ |
| US-055 | Apply + show surge | E5/F12 | pricing | 3 | ☑ |
| US-056 | Cap surge | E5/F12 | pricing | 1 | ☑ |
| US-057 | Final fare from actuals | E5/F13 | pricing | 3 | ☑ |
| US-058 | Reconcile vs quote | E5/F13 | pricing | 2 | ☑ |
| US-059 | Expose final fare to trip | E5/F13 | pricing | 2 | ☑ |

## Release R3 — Trust & Comms
| ID | Story | Epic/Feat | Svc | pts | Status |
|---|---|---|---|---|---|
| [US-073](user-stories/US-073-rate-after-trip.md) | Rate after completed trip | E7/F18 | rating | 3 | ☑ |
| US-074 | Rating window opens on completion | E7/F18 | rating | 2 | ☑ |
| US-075 | Rolling reputation | E7/F18 | rating | 3 | ☑ |
| US-076 | Low reputation gates matching | E7/F18 | rating | 3 | ☑ |
| US-077 | Register device token | E7/F19 | notification | 2 | ☑ |
| US-078 | Notify rider of trip events | E7/F19 | notification | 3 | ☑ |
| US-079 | Notify driver of new offer | E7/F19 | notification | 2 | ☑ |
| US-080 | Idempotent notification sends | E7/F19 | notification | 3 | ☑ |
| US-039 | Driver uploads document | E1/F08 | user | 3 | ☑ |
| US-040 | Ops approves/rejects document | E1/F08 | user | 3 | ☑ |
| US-041 | All docs approved → DriverApproved | E1/F08 | user | 2 | ☑ |
| US-042 | Suspend on expired docs | E1/F08 | user | 2 | ☑ |

## Definition-of-Done — Cross-cutting (tracked separately)
| # | Item | Status |
|---|---|---|
| DoD-1 | Contract tests: `pkg/oapitest` + auth handler contract suite | ☑ |
| DoD-2 | golangci-lint clean across all modules | ☑ |
| DoD-3 | `scripts/smoke-test.sh` — full rider journey against live stack | ☑ |
| DoD-4 | Prometheus RED metrics middleware on all services | ☑ |
| DoD-5 | JetStream consumer integration tests (7/7 passing) | ☑ |
| DoD-6 | Admin API role guard in gateway | ☑ |
| DoD-7 | Flutter mobile scaffold (rider + driver flavors, Riverpod, test-first) | ☑ |

## Backlog hygiene
- Order top-to-bottom is priority. Don't pull below a blocked dependency.
- When a story is pulled, the agent sets it ◐ and creates/links its story file if missing.
- On Done, set ☑ here and tick the task checkboxes in the story file.
- Totals: 80 stories across 7 epics / 20 features / 4 releases.
