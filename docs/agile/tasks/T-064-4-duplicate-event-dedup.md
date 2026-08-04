# T-064-4 — Duplicate TripCompleted does not double-charge

- **Story:** US-064 · **Service:** payment-service · **Skill:** go-tdd-backend
- **Depends on:** T-064-2 (dedup store), T-064-3 (capture transition)

## Goal
Prove at-least-once delivery is safe: the same `TripCompleted` processed twice captures once.

## RED
```go
func TestHandleTripCompleted_DuplicateCapturesOnce(t *testing.T) {
    h, psp := newCaptureHandler(t)             // psp = fake recording calls
    evt := tripCompleted("trip-123", money(1850, "USD"))

    require.NoError(t, h.Handle(ctx, evt))
    require.NoError(t, h.Handle(ctx, evt))     // duplicate delivery

    require.Equal(t, 1, psp.CaptureCalls("trip-123"), "PSP captured at most once")
    require.Equal(t, "CAPTURED", h.ChargeState("trip-123"))
    require.True(t, h.LedgerBalanced("trip-123"))   // reuse T-064-1 invariant
    require.Equal(t, 1, h.PaymentCapturedEvents("trip-123"))
}
```
Fails until dedup gates the handler.

## GREEN
In the handler: compute `CaptureKey(tripID)`, call `dedupStore.Apply`; if `false`, return
without calling the PSP. If `true`, call PSP capture, write balanced ledger entries, emit
`PaymentCaptured` — all in one transaction with the dedup mark.

## REFACTOR
Pull the "apply-once" guard into a small helper `withIdempotency(key, fn)` reused by void,
partial-capture, and refund handlers (F16) so the pattern isn't re-implemented.

## Done check
- Test green; run with `-race`. Ledger invariant holds. No duplicate `PaymentCaptured`.
- Commit: `feat(payment): idempotent capture on duplicate events (US-064)`.
