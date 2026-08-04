// Package postgres provides pgx-backed implementations of user-service ports.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"rideflow.io/user/internal/domain"
	"rideflow.io/user/internal/ports"
)

// ---- ProfileRepo ----------------------------------------------------------

type ProfileRepo struct{ pool *pgxpool.Pool }

func NewProfileRepo(p *pgxpool.Pool) *ProfileRepo { return &ProfileRepo{pool: p} }

func (r *ProfileRepo) Create(ctx context.Context, p *domain.Profile) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO profiles (id, display_name, phone, role, created_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (id) DO NOTHING`,
		p.ID, p.DisplayName, p.Phone, string(p.Role), p.CreatedAt,
	)
	return err
}

func (r *ProfileRepo) FindByID(ctx context.Context, id string) (*domain.Profile, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id, display_name, phone, role, created_at
		FROM profiles WHERE id = $1`, id)
	var p domain.Profile
	var role string
	err := row.Scan(&p.ID, &p.DisplayName, &p.Phone, &role, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan profile: %w", err)
	}
	p.Role = domain.Role(role)
	return &p, nil
}

func (r *ProfileRepo) Update(ctx context.Context, p *domain.Profile) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE profiles SET display_name = $1 WHERE id = $2`,
		p.DisplayName, p.ID,
	)
	return err
}

// ---- DriverRepo -----------------------------------------------------------

type DriverRepo struct{ pool *pgxpool.Pool }

func NewDriverRepo(p *pgxpool.Pool) *DriverRepo { return &DriverRepo{pool: p} }

func (r *DriverRepo) FindByProfileID(ctx context.Context, profileID string) (*domain.DriverProfile, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT profile_id, status, rating_avg
		FROM driver_profiles WHERE profile_id = $1`, profileID)
	var dp domain.DriverProfile
	var status string
	err := row.Scan(&dp.ProfileID, &status, &dp.RatingAvg)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan driver profile: %w", err)
	}
	dp.Status = domain.DriverStatus(status)
	return &dp, nil
}

func (r *DriverRepo) CreateDriver(ctx context.Context, dp *domain.DriverProfile) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO driver_profiles (profile_id, status)
		VALUES ($1, $2)`,
		dp.ProfileID, string(dp.Status),
	)
	return err
}

func (r *DriverRepo) UpdateDriver(ctx context.Context, dp *domain.DriverProfile) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE driver_profiles SET status=$2 WHERE profile_id=$1`,
		dp.ProfileID, string(dp.Status))
	return err
}

func (r *DriverRepo) FindVehiclesByDriver(ctx context.Context, driverID string) ([]*domain.Vehicle, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, driver_id, plate, product_type
		FROM vehicles WHERE driver_id = $1 ORDER BY created_at`, driverID)
	if err != nil {
		return nil, fmt.Errorf("query vehicles: %w", err)
	}
	defer rows.Close()

	var out []*domain.Vehicle
	for rows.Next() {
		var v domain.Vehicle
		var pt string
		if err := rows.Scan(&v.ID, &v.DriverID, &v.Plate, &pt); err != nil {
			return nil, fmt.Errorf("scan vehicle: %w", err)
		}
		v.ProductType = domain.ProductType(pt)
		out = append(out, &v)
	}
	return out, rows.Err()
}

func (r *DriverRepo) FindVehicleByID(ctx context.Context, id string) (*domain.Vehicle, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id, driver_id, plate, product_type
		FROM vehicles WHERE id = $1`, id)
	var v domain.Vehicle
	var pt string
	err := row.Scan(&v.ID, &v.DriverID, &v.Plate, &pt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan vehicle: %w", err)
	}
	v.ProductType = domain.ProductType(pt)
	return &v, nil
}

func (r *DriverRepo) CreateVehicle(ctx context.Context, v *domain.Vehicle) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO vehicles (id, driver_id, plate, product_type)
		VALUES ($1, $2, $3, $4)`,
		v.ID, v.DriverID, v.Plate, string(v.ProductType),
	)
	return err
}

func (r *DriverRepo) UpdateVehicle(ctx context.Context, v *domain.Vehicle) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE vehicles SET plate = $1, product_type = $2 WHERE id = $3`,
		v.Plate, string(v.ProductType), v.ID,
	)
	return err
}

// ---- DocumentRepo -----------------------------------------------------------

type DocumentRepo struct{ pool *pgxpool.Pool }

func NewDocumentRepo(p *pgxpool.Pool) *DocumentRepo { return &DocumentRepo{pool: p} }

func (r *DocumentRepo) Upsert(ctx context.Context, d *domain.Document) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO driver_documents (id, driver_id, type, file_url, status, expires_at, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (driver_id, type) DO UPDATE
		SET file_url=EXCLUDED.file_url, status='pending', expires_at=EXCLUDED.expires_at`,
		d.ID, d.DriverID, d.Type, d.FileURL, string(d.Status), d.ExpiresAt, d.CreatedAt)
	return err
}

func (r *DocumentRepo) FindByID(ctx context.Context, id string) (*domain.Document, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id, driver_id, type, file_url, status, expires_at, reviewed_by, reviewed_at, created_at
		FROM driver_documents WHERE id=$1`, id)
	d := &domain.Document{}
	var status string
	var reviewedBy *string
	err := row.Scan(&d.ID, &d.DriverID, &d.Type, &d.FileURL, &status, &d.ExpiresAt, &reviewedBy, &d.ReviewedAt, &d.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrDocumentNotFound
	}
	if err != nil {
		return nil, err
	}
	d.Status = domain.DocumentStatus(status)
	if reviewedBy != nil {
		d.ReviewedBy = *reviewedBy
	}
	return d, nil
}

func (r *DocumentRepo) UpdateStatus(ctx context.Context, id string, status domain.DocumentStatus, reviewedBy string, reviewedAt time.Time) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE driver_documents SET status=$2, reviewed_by=$3, reviewed_at=$4 WHERE id=$1`,
		id, string(status), reviewedBy, reviewedAt)
	return err
}

func (r *DocumentRepo) ListByDriver(ctx context.Context, driverID string) ([]*domain.Document, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, driver_id, type, file_url, status, expires_at, reviewed_by, reviewed_at, created_at
		FROM driver_documents WHERE driver_id=$1`, driverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Document
	for rows.Next() {
		d := &domain.Document{}
		var status string
		var reviewedBy *string
		if err := rows.Scan(&d.ID, &d.DriverID, &d.Type, &d.FileURL, &status, &d.ExpiresAt, &reviewedBy, &d.ReviewedAt, &d.CreatedAt); err != nil {
			return nil, err
		}
		d.Status = domain.DocumentStatus(status)
		if reviewedBy != nil {
			d.ReviewedBy = *reviewedBy
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Ensure repos implement their port interfaces at compile time.
var _ ports.ProfileRepository = (*ProfileRepo)(nil)
var _ ports.DriverRepository = (*DriverRepo)(nil)
var _ ports.DocumentRepository = (*DocumentRepo)(nil)
