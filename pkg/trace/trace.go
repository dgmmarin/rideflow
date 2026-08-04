// Package trace provides lightweight request-ID propagation (US-003).
// It does not use OpenTelemetry; a later ADR can migrate to OTEL if needed.
package trace

import (
	"context"
	"net/http"

	"github.com/google/uuid"
)

type ctxKey struct{}

// Middleware reads X-Request-ID (or X-Trace-ID) from the incoming request.
// If absent, it generates a new UUID. The ID is stored in context and echoed
// in the response header so clients can correlate logs with requests.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" {
			id = r.Header.Get("X-Trace-ID")
		}
		if id == "" {
			id = uuid.New().String()
		}
		ctx := context.WithValue(r.Context(), ctxKey{}, id)
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// FromContext retrieves the trace ID from the context, or "" if absent.
func FromContext(ctx context.Context) string {
	id, _ := ctx.Value(ctxKey{}).(string)
	return id
}

// InjectHeader sets X-Request-ID on an outgoing request, propagating the
// trace ID from ctx (gRPC callers use InjectMetadata in their adapter).
func InjectHeader(ctx context.Context, req *http.Request) {
	if id := FromContext(ctx); id != "" {
		req.Header.Set("X-Request-ID", id)
	}
}
