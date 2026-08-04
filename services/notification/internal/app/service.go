// Package app contains the notification-service use-cases.
package app

import (
	"context"
	"log/slog"

	"rideflow.io/notification/internal/domain"
	"rideflow.io/notification/internal/ports"
)

// Deps collects all driven ports.
type Deps struct {
	Tokens ports.DeviceTokenRepo
	Notifs ports.NotificationRepo
	Push   ports.PushClient
	IDs    ports.IDGen
	Clock  ports.Clock
}

// NotificationService provides notification use-cases.
type NotificationService struct{ d Deps }

func NewNotificationService(d Deps) *NotificationService { return &NotificationService{d: d} }

// RegisterToken stores or updates a user's device push token (US-077).
func (s *NotificationService) RegisterToken(ctx context.Context, userID, token, platform string) (*domain.DeviceToken, error) {
	t := &domain.DeviceToken{
		ID:        s.d.IDs.New(),
		UserID:    userID,
		Token:     token,
		Platform:  platform,
		CreatedAt: s.d.Clock.Now(),
	}
	if err := s.d.Tokens.Upsert(ctx, t); err != nil {
		return nil, err
	}
	return t, nil
}

// NotifyUser sends a push notification to all of a user's registered devices (US-078, US-079, US-080).
// idempotentKey prevents duplicate sends for the same event.
func (s *NotificationService) NotifyUser(ctx context.Context, userID, idempotentKey, title, body string, data map[string]string) {
	n := &domain.Notification{
		ID:            s.d.IDs.New(),
		UserID:        userID,
		Title:         title,
		Body:          body,
		Data:          data,
		IdempotentKey: idempotentKey,
		CreatedAt:     s.d.Clock.Now(),
	}

	// Idempotency check (US-080).
	sent, err := s.d.Notifs.MarkSent(ctx, idempotentKey, n)
	if err != nil || !sent {
		return // already sent or error — skip
	}

	tokens, err := s.d.Tokens.ListByUser(ctx, userID)
	if err != nil {
		slog.Warn("ListByUser failed", "user_id", userID, "err", err)
		return
	}
	for _, t := range tokens {
		if err := s.d.Push.Send(ctx, t.Token, t.Platform, title, body, data); err != nil {
			slog.Warn("push send failed", "user_id", userID, "token_id", t.ID, "err", err)
		}
	}
}
