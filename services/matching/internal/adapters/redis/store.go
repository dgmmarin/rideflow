// Package redis implements ports.OfferStore using go-redis.
package redis

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
	"rideflow.io/matching/internal/domain"
	"rideflow.io/matching/internal/ports"
)

const claimTTL = 24 * time.Hour

// OfferStore implements ports.OfferStore using Redis.
type OfferStore struct{ rdb *redis.Client }

func NewOfferStore(rdb *redis.Client) *OfferStore { return &OfferStore{rdb: rdb} }

type offerJSON struct {
	TripID      string    `json:"trip_id"`
	DriverID    string    `json:"driver_id"`
	Candidates  []string  `json:"candidates"`
	PickupLat   float64   `json:"pickup_lat"`
	PickupLng   float64   `json:"pickup_lng"`
	ProductType string    `json:"product_type"`
	ExpiresAt   time.Time `json:"expires_at"`
}

func (s *OfferStore) Save(ctx context.Context, o *domain.Offer, ttl time.Duration) error {
	b, err := json.Marshal(offerJSON{
		TripID:      o.TripID,
		DriverID:    o.DriverID,
		Candidates:  o.Candidates,
		PickupLat:   o.PickupLat,
		PickupLng:   o.PickupLng,
		ProductType: o.ProductType,
		ExpiresAt:   o.ExpiresAt,
	})
	if err != nil {
		return err
	}
	return s.rdb.Set(ctx, offerKey(o.TripID), b, ttl).Err()
}

func (s *OfferStore) Load(ctx context.Context, tripID string) (*domain.Offer, error) {
	raw, err := s.rdb.Get(ctx, offerKey(tripID)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, domain.ErrOfferNotFound
	}
	if err != nil {
		return nil, err
	}
	var oj offerJSON
	if err := json.Unmarshal(raw, &oj); err != nil {
		return nil, err
	}
	return &domain.Offer{
		TripID:      oj.TripID,
		DriverID:    oj.DriverID,
		Candidates:  oj.Candidates,
		PickupLat:   oj.PickupLat,
		PickupLng:   oj.PickupLng,
		ProductType: oj.ProductType,
		ExpiresAt:   oj.ExpiresAt,
	}, nil
}

func (s *OfferStore) Delete(ctx context.Context, tripID string) error {
	return s.rdb.Del(ctx, offerKey(tripID)).Err()
}

// Claim attempts an atomic single-winner SETNX. Returns true if this caller won.
func (s *OfferStore) Claim(ctx context.Context, tripID, driverID string) (bool, error) {
	return s.rdb.SetNX(ctx, claimKey(tripID), driverID, claimTTL).Result()
}

// ClaimHolder returns the driver that won the claim for tripID, or "" if none.
func (s *OfferStore) ClaimHolder(ctx context.Context, tripID string) (string, error) {
	holder, err := s.rdb.Get(ctx, claimKey(tripID)).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return holder, nil
}

type pendingJSON struct {
	TripID      string    `json:"trip_id"`
	DriverID    string    `json:"driver_id"`
	PickupLat   float64   `json:"pickup_lat"`
	PickupLng   float64   `json:"pickup_lng"`
	ProductType string    `json:"product_type"`
	ExpiresAt   time.Time `json:"expires_at"`
}

// SetPending stores the offer outstanding to a driver (keyed by driver) for replay.
func (s *OfferStore) SetPending(ctx context.Context, n ports.OfferNotification, ttl time.Duration) error {
	b, err := json.Marshal(pendingJSON{
		TripID:      n.TripID,
		DriverID:    n.DriverID,
		PickupLat:   n.PickupLat,
		PickupLng:   n.PickupLng,
		ProductType: n.ProductType,
		ExpiresAt:   n.ExpiresAt,
	})
	if err != nil {
		return err
	}
	return s.rdb.Set(ctx, pendingKey(n.DriverID), b, ttl).Err()
}

// GetPending returns the driver's outstanding offer, or (nil, nil) if none.
func (s *OfferStore) GetPending(ctx context.Context, driverID string) (*ports.OfferNotification, error) {
	raw, err := s.rdb.Get(ctx, pendingKey(driverID)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var pj pendingJSON
	if err := json.Unmarshal(raw, &pj); err != nil {
		return nil, err
	}
	return &ports.OfferNotification{
		TripID:      pj.TripID,
		DriverID:    pj.DriverID,
		PickupLat:   pj.PickupLat,
		PickupLng:   pj.PickupLng,
		ProductType: pj.ProductType,
		ExpiresAt:   pj.ExpiresAt,
	}, nil
}

// ClearPending removes a driver's outstanding offer.
func (s *OfferStore) ClearPending(ctx context.Context, driverID string) error {
	return s.rdb.Del(ctx, pendingKey(driverID)).Err()
}

func offerKey(tripID string) string     { return "matching:offer:" + tripID }
func claimKey(tripID string) string     { return "matching:claim:" + tripID }
func pendingKey(driverID string) string { return "matching:pending:" + driverID }
