// Package postgres implements ports.RatingRepository using pgx.
package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"rideflow.io/rating/internal/domain"
)

// RatingRepo implements ports.RatingRepository.
type RatingRepo struct{ pool *pgxpool.Pool }

func NewRatingRepo(pool *pgxpool.Pool) *RatingRepo { return &RatingRepo{pool: pool} }

func (r *RatingRepo) Create(ctx context.Context, rating *domain.Rating) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO ratings (id, trip_id, rater_id, ratee_id, score, comment, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		rating.ID, rating.TripID, rating.RaterID, rating.RateeID,
		rating.Score, rating.Comment, rating.CreatedAt)
	return err
}

func (r *RatingRepo) ExistsByTripAndRater(ctx context.Context, tripID, raterID string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM ratings WHERE trip_id=$1 AND rater_id=$2)`,
		tripID, raterID).Scan(&exists)
	return exists, err
}

func (r *RatingRepo) ListByRatee(ctx context.Context, rateeID string, limit int) ([]*domain.Rating, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, trip_id, rater_id, ratee_id, score, comment, created_at
		FROM ratings WHERE ratee_id=$1 ORDER BY created_at DESC LIMIT $2`,
		rateeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Rating
	for rows.Next() {
		rt := &domain.Rating{}
		if err := rows.Scan(&rt.ID, &rt.TripID, &rt.RaterID, &rt.RateeID, &rt.Score, &rt.Comment, &rt.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, rt)
	}
	return out, rows.Err()
}
