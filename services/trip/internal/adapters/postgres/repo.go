// Package postgres implements ports.TripRepository using pgx.
package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"rideflow.io/trip/internal/domain"
)

// TripRepo implements ports.TripRepository.
type TripRepo struct{ pool *pgxpool.Pool }

func NewTripRepo(pool *pgxpool.Pool) *TripRepo { return &TripRepo{pool: pool} }

func (r *TripRepo) Create(ctx context.Context, t *domain.Trip) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO trips (id, rider_id, driver_id, state, pickup_lat, pickup_lng,
		                   dropoff_lat, dropoff_lng, product_type, quote_id,
		                   fare_minor, currency, distance_m, duration_s, requested_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		t.ID, t.RiderID, t.DriverID, string(t.State),
		t.Pickup.Lat, t.Pickup.Lng, t.Dropoff.Lat, t.Dropoff.Lng,
		t.ProductType, t.QuoteID,
		t.QuotedFare.AmountMinor, t.QuotedFare.Currency,
		t.DistanceM, t.DurationS,
		t.RequestedAt,
	)
	return err
}

func (r *TripRepo) Update(ctx context.Context, t *domain.Trip) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE trips SET state=$2, driver_id=$3, fare_minor=$4, final_minor=$5 WHERE id=$1`,
		t.ID, string(t.State), t.DriverID, t.QuotedFare.AmountMinor, t.FinalFare.AmountMinor,
	)
	return err
}

func (r *TripRepo) FindByID(ctx context.Context, id string) (*domain.Trip, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id, rider_id, driver_id, state, pickup_lat, pickup_lng,
		       dropoff_lat, dropoff_lng, product_type, quote_id,
		       fare_minor, currency, distance_m, duration_s, final_minor, requested_at
		FROM trips WHERE id=$1`, id)

	var t domain.Trip
	var driverID *string
	err := row.Scan(
		&t.ID, &t.RiderID, &driverID, &t.State,
		&t.Pickup.Lat, &t.Pickup.Lng, &t.Dropoff.Lat, &t.Dropoff.Lng,
		&t.ProductType, &t.QuoteID,
		&t.QuotedFare.AmountMinor, &t.QuotedFare.Currency,
		&t.DistanceM, &t.DurationS, &t.FinalFare.AmountMinor,
		&t.RequestedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrTripNotFound
	}
	if err != nil {
		return nil, err
	}
	if driverID != nil {
		t.DriverID = *driverID
	}
	t.FinalFare.Currency = t.QuotedFare.Currency
	return &t, nil
}

func (r *TripRepo) AppendEvent(ctx context.Context, e *domain.TripEvent) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO trip_events (id, trip_id, type, payload, at)
		VALUES ($1,$2,$3,$4,$5)`,
		e.ID, e.TripID, e.Type, e.Payload, e.At,
	)
	return err
}

func (r *TripRepo) ListEvents(ctx context.Context, tripID string) ([]*domain.TripEvent, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, trip_id, type, payload, at
		FROM trip_events WHERE trip_id=$1 ORDER BY at ASC`, tripID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []*domain.TripEvent
	for rows.Next() {
		e := &domain.TripEvent{}
		if err := rows.Scan(&e.ID, &e.TripID, &e.Type, &e.Payload, &e.At); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}
