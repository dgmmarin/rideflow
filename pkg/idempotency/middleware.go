// Package idempotency provides an HTTP middleware that implements the
// Idempotency-Key pattern (US-005): the first request executes normally;
// subsequent requests with the same key within a TTL return the cached response.
//
// The Store interface is implemented per-service (Postgres or Redis backed).
package idempotency

import (
	"bytes"
	"context"
	"net/http"
	"time"
)

const DefaultTTL = 24 * time.Hour

// Record is the data persisted for each unique (method, path, key) triple.
type Record struct {
	StatusCode int         `json:"status_code"`
	Headers    http.Header `json:"headers"`
	Body       []byte      `json:"body"`
}

// Store persists and retrieves idempotency records.
// Implementations must treat a missing key as (nil, nil).
type Store interface {
	Get(ctx context.Context, key string) (*Record, error)
	Set(ctx context.Context, key string, rec *Record, ttl time.Duration) error
}

// Middleware returns a chi-compatible middleware. Any request that includes an
// Idempotency-Key header is deduplicated: the first response is stored in store;
// subsequent requests with the same key replay it without calling the handler.
func Middleware(store Store) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := r.Header.Get("Idempotency-Key")
			if key == "" {
				next.ServeHTTP(w, r)
				return
			}
			storeKey := r.Method + ":" + r.URL.Path + ":" + key

			// Replay cached response if available.
			if rec, err := store.Get(r.Context(), storeKey); err == nil && rec != nil {
				for k, vals := range rec.Headers {
					for _, v := range vals {
						w.Header().Set(k, v)
					}
				}
				w.Header().Set("Idempotent-Replayed", "true")
				w.WriteHeader(rec.StatusCode)
				_, _ = w.Write(rec.Body)
				return
			}

			// Execute handler and capture response.
			rw := &captureWriter{ResponseWriter: w, code: http.StatusOK}
			next.ServeHTTP(rw, r)

			rec := &Record{
				StatusCode: rw.code,
				Headers:    w.Header().Clone(),
				Body:       rw.buf.Bytes(),
			}
			_ = store.Set(r.Context(), storeKey, rec, DefaultTTL)
		})
	}
}

// captureWriter wraps ResponseWriter to capture the written status + body.
type captureWriter struct {
	http.ResponseWriter
	code int
	buf  bytes.Buffer
}

func (c *captureWriter) WriteHeader(code int) {
	c.code = code
	c.ResponseWriter.WriteHeader(code)
}

func (c *captureWriter) Write(b []byte) (int, error) {
	c.buf.Write(b)
	return c.ResponseWriter.Write(b)
}
