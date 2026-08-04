// Package redis implements ports.LocationStore using Redis geo sets.
//
// Redis layout:
//
//	geo:{product_type}       — ZSET (geo set) of driver positions; entries persist
//	                           until GoOffline is called.
//	driver:online:{driverID} — JSON blob {product_type, lat, lon} with TTL equal to
//	                           PositionTTL; expires automatically when driver stops pinging.
//
// Stale drivers remain in the geo set but are filtered out by NearbyDrivers because their
// online key has expired. GoOffline removes both entries eagerly.
package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"rideflow.io/location/internal/domain"
	"rideflow.io/location/internal/ports"
)

const (
	geoKeyPrefix    = "geo:"
	onlineKeyPrefix = "driver:online:"
)

func geoKey(pt domain.ProductType) string { return geoKeyPrefix + string(pt) }
func onlineKey(driverID string) string    { return onlineKeyPrefix + driverID }

type onlineRecord struct {
	ProductType string  `json:"product_type"`
	Lat         float64 `json:"lat"`
	Lon         float64 `json:"lon"`
}

// Store implements ports.LocationStore backed by Redis.
type Store struct{ rdb *goredis.Client }

// NewStore wraps an existing Redis client.
func NewStore(rdb *goredis.Client) *Store { return &Store{rdb: rdb} }

// GoOnline adds the driver to the geo set for their product type and sets the online key.
func (s *Store) GoOnline(ctx context.Context, pos *domain.DriverPosition, ttl time.Duration) error {
	rec := onlineRecord{ProductType: string(pos.ProductType), Lat: pos.Lat, Lon: pos.Lon}
	b, _ := json.Marshal(rec)

	_, err := s.rdb.Pipelined(ctx, func(pipe goredis.Pipeliner) error {
		pipe.GeoAdd(ctx, geoKey(pos.ProductType), &goredis.GeoLocation{
			Name:      pos.DriverID,
			Longitude: pos.Lon,
			Latitude:  pos.Lat,
		})
		pipe.Set(ctx, onlineKey(pos.DriverID), b, ttl)
		return nil
	})
	return err
}

// UpdatePosition moves the driver in the geo set and refreshes their online key TTL.
func (s *Store) UpdatePosition(ctx context.Context, driverID string, lat, lon float64, ttl time.Duration) error {
	raw, err := s.rdb.Get(ctx, onlineKey(driverID)).Bytes()
	if err == goredis.Nil {
		return fmt.Errorf("driver %s not online", driverID)
	}
	if err != nil {
		return err
	}

	var rec onlineRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return err
	}
	rec.Lat, rec.Lon = lat, lon
	b, _ := json.Marshal(rec)

	pt := domain.ProductType(rec.ProductType)
	_, err = s.rdb.Pipelined(ctx, func(pipe goredis.Pipeliner) error {
		pipe.GeoAdd(ctx, geoKey(pt), &goredis.GeoLocation{
			Name:      driverID,
			Longitude: lon,
			Latitude:  lat,
		})
		pipe.Set(ctx, onlineKey(driverID), b, ttl)
		return nil
	})
	return err
}

// GoOffline removes the driver from both the geo set and the online key index.
func (s *Store) GoOffline(ctx context.Context, driverID string) error {
	raw, err := s.rdb.Get(ctx, onlineKey(driverID)).Bytes()
	if err == goredis.Nil {
		return nil // already offline — idempotent
	}
	if err != nil {
		return err
	}

	var rec onlineRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return err
	}

	pt := domain.ProductType(rec.ProductType)
	_, err = s.rdb.Pipelined(ctx, func(pipe goredis.Pipeliner) error {
		pipe.ZRem(ctx, geoKey(pt), driverID)
		pipe.Del(ctx, onlineKey(driverID))
		return nil
	})
	return err
}

// NearbyDrivers queries the geo set then filters to drivers whose online key is still alive.
func (s *Store) NearbyDrivers(ctx context.Context, lat, lon float64, radiusKm float64, pt domain.ProductType) ([]ports.NearbyCandidate, error) {
	locs, err := s.rdb.GeoSearchLocation(ctx, geoKey(pt), &goredis.GeoSearchLocationQuery{
		GeoSearchQuery: goredis.GeoSearchQuery{
			Longitude:  lon,
			Latitude:   lat,
			Radius:     radiusKm,
			RadiusUnit: "km",
			Sort:       "ASC",
			Count:      50,
		},
		WithCoord: true,
		WithDist:  true,
	}).Result()
	if err != nil {
		return nil, err
	}
	if len(locs) == 0 {
		return nil, nil
	}

	// Pipeline-check that each candidate's online key still exists (not stale / offline).
	cmds, err := s.rdb.Pipelined(ctx, func(pipe goredis.Pipeliner) error {
		for _, loc := range locs {
			pipe.Exists(ctx, onlineKey(loc.Name))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	out := make([]ports.NearbyCandidate, 0, len(locs))
	for i, loc := range locs {
		if cmds[i].(*goredis.IntCmd).Val() == 0 {
			continue // stale or offline
		}
		out = append(out, ports.NearbyCandidate{
			DriverID:   loc.Name,
			Lat:        loc.Latitude,
			Lon:        loc.Longitude,
			DistanceKm: loc.Dist,
		})
	}
	return out, nil
}
