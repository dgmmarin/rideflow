// Package domain holds the rating aggregate and business rules.
package domain

import (
	"errors"
	"time"
)

var (
	ErrRatingNotFound = errors.New("rating not found")
	ErrWindowClosed   = errors.New("rating window is closed")
	ErrAlreadyRated   = errors.New("already rated this trip")
	ErrInvalidScore   = errors.New("score must be between 1 and 5")
	ErrNotParticipant = errors.New("not a participant of this trip")
	ErrLowReputation  = errors.New("driver reputation below threshold")
)

// MinReputationScore is the threshold below which a driver cannot be offered trips (US-076).
const MinReputationScore = 3.0

// Rating records one participant rating another after a completed trip.
type Rating struct {
	ID        string
	TripID    string
	RaterID   string
	RateeID   string
	Score     int // 1–5
	Comment   string
	CreatedAt time.Time
}

// Validate returns ErrInvalidScore if score is out of range.
func (r *Rating) Validate() error {
	if r.Score < 1 || r.Score > 5 {
		return ErrInvalidScore
	}
	return nil
}

// Reputation is the aggregated score for a user.
type Reputation struct {
	UserID       string
	AverageScore float64
	Count        int
}

// MeetsThreshold reports whether the reputation qualifies for matching (US-076).
func (rep *Reputation) MeetsThreshold() bool {
	if rep.Count < 3 {
		return true // new drivers get the benefit of the doubt
	}
	return rep.AverageScore >= MinReputationScore
}
