// Package sms provides a log-only stub SMS provider for local development.
// Replace with a real SMS gateway adapter (e.g. Twilio) behind the same interface.
package sms

import (
	"context"
	"log/slog"
)

// LogProvider logs the OTP code instead of sending an SMS.
// In development the code is visible in service logs.
type LogProvider struct{}

func NewLogProvider() *LogProvider { return &LogProvider{} }

func (l *LogProvider) SendOTP(_ context.Context, phone, code string) error {
	slog.Info("OTP dispatched (stub)", "phone", phone, "code", code)
	return nil
}
