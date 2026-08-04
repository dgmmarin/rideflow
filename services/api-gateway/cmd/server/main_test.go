package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// deadlineRecorder records whether the write deadline was cleared (set to zero).
type deadlineRecorder struct {
	http.ResponseWriter
	cleared bool
}

func (d *deadlineRecorder) SetWriteDeadline(t time.Time) error {
	if t.IsZero() {
		d.cleared = true
	}
	return nil
}

// streamAwareTimeout must apply the request timeout to normal routes but exempt
// long-lived SSE streams (paths ending in /stream) — both skipping the context
// timeout and clearing the connection's write deadline so they aren't cut off.
func TestStreamAwareTimeout(t *testing.T) {
	cases := []struct {
		name         string
		path         string
		wantDeadline bool // request context should carry a timeout
		wantCleared  bool // write deadline cleared for SSE
	}{
		{"trip SSE stream", "/v1/trips/abc/stream", false, true},
		{"driver offer stream", "/v1/drivers/me/stream", false, true},
		{"normal route", "/v1/quotes", true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var hadDeadline bool
			next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				_, hadDeadline = r.Context().Deadline()
			})
			dw := &deadlineRecorder{ResponseWriter: httptest.NewRecorder()}
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)

			streamAwareTimeout(30*time.Second)(next).ServeHTTP(dw, req)

			if hadDeadline != tc.wantDeadline {
				t.Errorf("context deadline present = %v, want %v", hadDeadline, tc.wantDeadline)
			}
			if dw.cleared != tc.wantCleared {
				t.Errorf("write deadline cleared = %v, want %v", dw.cleared, tc.wantCleared)
			}
		})
	}
}
