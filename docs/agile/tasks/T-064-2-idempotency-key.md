# T-064-2 — Idempotency key derivation + dedup store

- **Story:** US-064 · **Service:** payment-service · **Skill:** go-tdd-backend
- **Depends on:** T-064-1 (ledger invariant check exists)

## Goal
Make every PSP-mutating operation keyed so retries can't double-charge. The key for a
capture is `hash(tripId, "capture")`; a dedup store records keys already applied.

## RED
```go
func TestIdempotencyKey_StableForSameIntent(t *testing.T) {
    k1 := CaptureKey("trip-123")
    k2 := CaptureKey("trip-123")
    require.Equal(t, k1, k2, "same trip+intent -> same key")
    require.NotEqual(t, k1, CaptureKey("trip-999"))
}

func TestDedupStore_SecondApplyIsNoop(t *testing.T) {
    s := newDedupStore(t)                      // real Postgres via testcontainers
    first, err := s.Apply(ctx, "k-abc")
    require.NoError(t, err); require.True(t, first)
    second, err := s.Apply(ctx, "k-abc")
    require.NoError(t, err); require.False(t, second, "already applied")
}
```
Both fail initially (functions don't exist).

## GREEN
- `CaptureKey(tripID) = hex(sha256("capture:" + tripID))`.
- `dedupStore.Apply(key)` inserts the key with a UNIQUE constraint; returns `true` on insert,
  `false` on conflict. The UNIQUE index is the real guarantee, not app logic.

## REFACTOR
Wrap apply+capture in one DB transaction so the dedup mark and the ledger write commit
atomically; a crash between them must not leave a captured charge unrecorded.

## Done check
- Both tests green; UNIQUE constraint present in a migration.
- Commit: `feat(payment): idempotency key + dedup store (US-064)`.
