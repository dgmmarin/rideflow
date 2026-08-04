// Package push implements ports.PushClient using a stub (real FCM/APNS integration TBD).
package push

import (
	"context"
	"log/slog"
)

// StubClient logs notification sends instead of calling a real push gateway.
type StubClient struct{}

func NewStubClient() *StubClient { return &StubClient{} }

func (c *StubClient) Send(_ context.Context, token, platform, title, body string, data map[string]string) error {
	slog.Info("push notification",
		"platform", platform,
		"token_prefix", safePrefix(token, 8),
		"title", title,
		"body", body,
		"data", data,
	)
	return nil
}

func safePrefix(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
