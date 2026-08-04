// Package app contains the rating-service use-cases.
package app

import (
	"context"
	"time"

	"rideflow.io/rating/internal/domain"
	"rideflow.io/rating/internal/ports"
)

// RatingWindowDuration is how long participants can rate each other after a trip (US-074).
const RatingWindowDuration = 24 * time.Hour

// ReputationSampleSize is how many recent ratings are averaged for reputation (US-075).
const ReputationSampleSize = 50

// Deps collects all driven ports.
type Deps struct {
	Ratings ports.RatingRepository
	Windows ports.WindowStore
	Events  ports.EventPublisher
	IDs     ports.IDGen
	Clock   ports.Clock
}

// RatingService provides rating use-cases.
type RatingService struct{ d Deps }

func NewRatingService(d Deps) *RatingService { return &RatingService{d: d} }

// OpenRatingWindow opens the 24-hour window when a trip completes (US-074).
func (s *RatingService) OpenRatingWindow(ctx context.Context, tripID string) error {
	deadline := s.d.Clock.Now().Add(RatingWindowDuration)
	return s.d.Windows.Open(ctx, tripID, deadline)
}

// SubmitRating records a rating from one participant to another (US-073).
func (s *RatingService) SubmitRating(ctx context.Context, tripID, raterID, rateeID string, score int, comment string) (*domain.Rating, error) {
	open, err := s.d.Windows.IsOpen(ctx, tripID)
	if err != nil {
		return nil, err
	}
	if !open {
		return nil, domain.ErrWindowClosed
	}

	exists, err := s.d.Ratings.ExistsByTripAndRater(ctx, tripID, raterID)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, domain.ErrAlreadyRated
	}

	r := &domain.Rating{
		ID:        s.d.IDs.New(),
		TripID:    tripID,
		RaterID:   raterID,
		RateeID:   rateeID,
		Score:     score,
		Comment:   comment,
		CreatedAt: s.d.Clock.Now(),
	}
	if err := r.Validate(); err != nil {
		return nil, err
	}
	if err := s.d.Ratings.Create(ctx, r); err != nil {
		return nil, err
	}
	return r, nil
}

// GetReputation computes the rolling average over recent ratings (US-075).
func (s *RatingService) GetReputation(ctx context.Context, userID string) (*domain.Reputation, error) {
	ratings, err := s.d.Ratings.ListByRatee(ctx, userID, ReputationSampleSize)
	if err != nil {
		return nil, err
	}
	rep := &domain.Reputation{UserID: userID, Count: len(ratings)}
	if len(ratings) == 0 {
		rep.AverageScore = 5.0 // default for new users
		return rep, nil
	}
	var total float64
	for _, r := range ratings {
		total += float64(r.Score)
	}
	rep.AverageScore = total / float64(len(ratings))
	return rep, nil
}
