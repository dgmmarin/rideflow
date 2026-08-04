# T-020-3 — Single-winner acceptance under concurrency

- **Story:** US-020 · **Service:** matching-service (+ trip-service) · **Skill:** go-tdd-backend
- **Depends on:** T-020-2 (legal transition exists)

## Goal
Guarantee that when two drivers race to accept the same offered trip, **exactly one wins**.
This is the correctness crux of matching; it must be proven, not assumed.

## RED — write the failing test first
A concurrent test that fires N goroutines all trying to claim the same trip:

```go
func TestAcceptOffer_SingleWinnerUnderConcurrency(t *testing.T) {
    m := newTestMatcher(t)                  // backed by a real Redis (testcontainers)
    tripID := m.seedOfferedTrip(t, drivers(10))

    var wins int64
    var wg sync.WaitGroup
    for _, d := range drivers(10) {
        wg.Add(1)
        go func(driverID string) {
            defer wg.Done()
            if ok, _ := m.Accept(ctx, tripID, driverID); ok {
                atomic.AddInt64(&wins, 1)
            }
        }(d)
    }
    wg.Wait()

    require.Equal(t, int64(1), atomic.LoadInt64(&wins), "exactly one driver may win")
}
```
Run it. It must fail (no claim logic yet), proving the test bites.

## GREEN — minimum implementation
Use an atomic claim in Redis: `SET claim:{tripID} {driverID} NX` (set-if-absent).
The single goroutine whose `NX` succeeds is the winner; everyone else gets `false`.
On win, advance trip-service MATCHING→MATCHED and proceed to T-020-4 (cancel siblings).

## REFACTOR
Extract the claim into a small `OfferClaim` interface so it can be faked in pure unit
tests and swapped if the broker changes. Keep the Redis impl behind it.

## Done check
- Concurrent test green and not flaky (run with `-race`, repeat with `-count=20`).
- `-race` clean. Lint/vet/format clean.
- Commit: `feat(matching): single-winner offer claim (US-020)`.
