// Package postgres implements notification service repositories.
package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"rideflow.io/notification/internal/domain"
)

// TokenRepo implements ports.DeviceTokenRepo.
type TokenRepo struct{ pool *pgxpool.Pool }

func NewTokenRepo(pool *pgxpool.Pool) *TokenRepo { return &TokenRepo{pool: pool} }

func (r *TokenRepo) Upsert(ctx context.Context, t *domain.DeviceToken) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO device_tokens (id, user_id, token, platform, created_at)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (user_id, token) DO UPDATE SET platform=EXCLUDED.platform`,
		t.ID, t.UserID, t.Token, t.Platform, t.CreatedAt)
	return err
}

func (r *TokenRepo) ListByUser(ctx context.Context, userID string) ([]*domain.DeviceToken, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, user_id, token, platform, created_at
		FROM device_tokens WHERE user_id=$1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.DeviceToken
	for rows.Next() {
		t := &domain.DeviceToken{}
		if err := rows.Scan(&t.ID, &t.UserID, &t.Token, &t.Platform, &t.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// NotifRepo implements ports.NotificationRepo.
type NotifRepo struct{ pool *pgxpool.Pool }

func NewNotifRepo(pool *pgxpool.Pool) *NotifRepo { return &NotifRepo{pool: pool} }

// MarkSent inserts the notification record and returns true if it's new (not a duplicate).
func (r *NotifRepo) MarkSent(ctx context.Context, idempotentKey string, n *domain.Notification) (bool, error) {
	now := time.Now().UTC()
	tag, err := r.pool.Exec(ctx, `
		INSERT INTO sent_notifications (idempotent_key, user_id, title, body, sent_at)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (idempotent_key) DO NOTHING`,
		idempotentKey, n.UserID, n.Title, n.Body, now)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}
