// Package domain contains the matching-service aggregate.
package domain

import (
	"errors"
	"time"
)

var (
	ErrOfferNotFound  = errors.New("offer not found")
	ErrAlreadyClaimed = errors.New("trip already claimed by another driver")
	ErrNotOffered     = errors.New("offer not addressed to this driver")
)

// Offer represents an open trip offer to a specific driver. Pickup and
// ProductType are carried so the offer can be pushed to the driver app with
// enough context to display/route (dropoff is not known to matching).
type Offer struct {
	TripID      string
	DriverID    string   // current offer recipient
	Candidates  []string // remaining candidates to try after this driver
	PickupLat   float64
	PickupLng   float64
	ProductType string
	ExpiresAt   time.Time
}

func (o *Offer) IsExpired(now time.Time) bool { return now.After(o.ExpiresAt) }
