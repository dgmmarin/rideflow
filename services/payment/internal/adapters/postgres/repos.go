// Package postgres implements the payment-service driven ports using pgx.
package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"rideflow.io/payment/internal/domain"
)

// --- PaymentMethodRepo ---

type MethodRepo struct{ pool *pgxpool.Pool }

func NewMethodRepo(pool *pgxpool.Pool) *MethodRepo { return &MethodRepo{pool: pool} }

func (r *MethodRepo) Create(ctx context.Context, m *domain.PaymentMethod) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO payment_methods (id,user_id,token,brand,last4,is_default,created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		m.ID, m.UserID, m.Token, m.Brand, m.Last4, m.IsDefault, m.CreatedAt)
	return err
}

func (r *MethodRepo) FindByID(ctx context.Context, id string) (*domain.PaymentMethod, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id,user_id,token,brand,last4,is_default,created_at
		FROM payment_methods WHERE id=$1`, id)
	return scanMethod(row)
}

func (r *MethodRepo) ListByUser(ctx context.Context, userID string) ([]*domain.PaymentMethod, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id,user_id,token,brand,last4,is_default,created_at
		FROM payment_methods WHERE user_id=$1 ORDER BY created_at ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.PaymentMethod
	for rows.Next() {
		m, err := scanMethod(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *MethodRepo) SetDefault(ctx context.Context, userID, methodID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `UPDATE payment_methods SET is_default=FALSE WHERE user_id=$1`, userID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE payment_methods SET is_default=TRUE WHERE id=$1 AND user_id=$2`, methodID, userID)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *MethodRepo) Delete(ctx context.Context, id, userID string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM payment_methods WHERE id=$1 AND user_id=$2`, id, userID)
	return err
}

func (r *MethodRepo) DefaultForUser(ctx context.Context, userID string) (*domain.PaymentMethod, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id,user_id,token,brand,last4,is_default,created_at
		FROM payment_methods WHERE user_id=$1 AND is_default=TRUE LIMIT 1`, userID)
	m, err := scanMethod(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNoDefaultMethod
	}
	return m, err
}

func scanMethod(row pgx.Row) (*domain.PaymentMethod, error) {
	m := &domain.PaymentMethod{}
	err := row.Scan(&m.ID, &m.UserID, &m.Token, &m.Brand, &m.Last4, &m.IsDefault, &m.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrPaymentMethodNotFound
	}
	return m, err
}

// --- AuthorizationRepo ---

type AuthRepo struct{ pool *pgxpool.Pool }

func NewAuthRepo(pool *pgxpool.Pool) *AuthRepo { return &AuthRepo{pool: pool} }

func (r *AuthRepo) Create(ctx context.Context, a *domain.Authorization) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO authorizations
		(id,trip_id,rider_id,payment_method_id,amount_minor,currency,psp_auth_id,status,created_at,updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		a.ID, a.TripID, a.RiderID, a.PaymentMethodID,
		a.AmountMinor, a.Currency, a.PSPAuthID, string(a.Status),
		a.CreatedAt, a.UpdatedAt)
	return err
}

func (r *AuthRepo) FindByTripID(ctx context.Context, tripID string) (*domain.Authorization, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id,trip_id,rider_id,payment_method_id,amount_minor,currency,psp_auth_id,status,created_at,updated_at
		FROM authorizations WHERE trip_id=$1`, tripID)
	a := &domain.Authorization{}
	var status string
	err := row.Scan(&a.ID, &a.TripID, &a.RiderID, &a.PaymentMethodID,
		&a.AmountMinor, &a.Currency, &a.PSPAuthID, &status, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errors.New("authorization not found")
	}
	if err != nil {
		return nil, err
	}
	a.Status = domain.AuthStatus(status)
	return a, nil
}

func (r *AuthRepo) UpdateStatus(ctx context.Context, id string, status domain.AuthStatus, pspAuthID string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE authorizations SET status=$2, psp_auth_id=CASE WHEN $3='' THEN psp_auth_id ELSE $3 END,
		updated_at=NOW() WHERE id=$1`, id, string(status), pspAuthID)
	return err
}

// --- LedgerRepo ---

type LedgerRepo struct{ pool *pgxpool.Pool }

func NewLedgerRepo(pool *pgxpool.Pool) *LedgerRepo { return &LedgerRepo{pool: pool} }

func (r *LedgerRepo) Append(ctx context.Context, e *domain.LedgerEntry) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO ledger_entries (id,trip_id,type,amount_minor,currency,reference,created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		e.ID, e.TripID, e.Type, e.AmountMinor, e.Currency, e.Reference, e.CreatedAt)
	return err
}

func (r *LedgerRepo) ListByTrip(ctx context.Context, tripID string) ([]*domain.LedgerEntry, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id,trip_id,type,amount_minor,currency,reference,created_at
		FROM ledger_entries WHERE trip_id=$1 ORDER BY created_at ASC`, tripID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.LedgerEntry
	for rows.Next() {
		e := &domain.LedgerEntry{}
		if err := rows.Scan(&e.ID, &e.TripID, &e.Type, &e.AmountMinor, &e.Currency, &e.Reference, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// --- IdempotencyStore ---

type IdempotencyStore struct{ pool *pgxpool.Pool }

func NewIdempotencyStore(pool *pgxpool.Pool) *IdempotencyStore {
	return &IdempotencyStore{pool: pool}
}
