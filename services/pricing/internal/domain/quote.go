package domain

import (
	"errors"
	"math"
	"time"
)

var (
	ErrUnknownProduct = errors.New("unknown product type")
	ErrQuoteExpired   = errors.New("quote expired")
	ErrQuoteNotFound  = errors.New("quote not found")
)

// FareRules holds the per-product pricing rates. All amounts are in the currency's minor unit.
type FareRules struct {
	BaseFare int64 // flat charge at trip start
	PerKm    int64 // charge per kilometre
	PerMin   int64 // charge per minute
	Currency string
}

// MaxSurgeMultiplier caps how high surge can go (US-056).
const MaxSurgeMultiplier = 3.0

// Calculate returns the upfront fare for a route. Pure function — no I/O.
// distanceM is metres; durationS is seconds.
func Calculate(rules FareRules, distanceM, durationS int64) Money {
	km := float64(distanceM) / 1000.0
	min := float64(durationS) / 60.0
	amount := rules.BaseFare +
		int64(math.Round(float64(rules.PerKm)*km)) +
		int64(math.Round(float64(rules.PerMin)*min))
	return Money{AmountMinor: amount, Currency: rules.Currency}
}

// ComputeSurge returns the surge multiplier based on nearby driver count (US-054).
// Fewer available drivers → higher multiplier, capped at MaxSurgeMultiplier.
func ComputeSurge(nearbyDrivers int) float64 {
	switch {
	case nearbyDrivers >= 5:
		return 1.0
	case nearbyDrivers >= 3:
		return 1.5
	case nearbyDrivers >= 1:
		return 2.0
	default:
		return MaxSurgeMultiplier
	}
}

// ApplySurge multiplies a fare by the surge multiplier (US-055).
func ApplySurge(base Money, multiplier float64) Money {
	return Money{
		AmountMinor: int64(math.Round(float64(base.AmountMinor) * multiplier)),
		Currency:    base.Currency,
	}
}

// Quote is the aggregate for an upfront price estimate.
type Quote struct {
	ID              string    `json:"id"`
	ProductType     string    `json:"product_type"`
	DistanceM       int64     `json:"distance_m"`
	DurationS       int64     `json:"duration_s"`
	Fare            Money     `json:"fare"`
	SurgeMultiplier float64   `json:"surge_multiplier"`
	ExpiresAt       time.Time `json:"expires_at"`
	CreatedAt       time.Time `json:"created_at"`
}

// IsExpired reports whether the quote can no longer be used.
func (q *Quote) IsExpired(now time.Time) bool {
	return now.After(q.ExpiresAt)
}
