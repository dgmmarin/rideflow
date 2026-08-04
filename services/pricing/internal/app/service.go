// Package app contains the pricing-service use-cases.
package app

import (
	"context"
	"fmt"
	"time"

	"rideflow.io/pricing/internal/domain"
	"rideflow.io/pricing/internal/ports"
)

// QuoteTTL is how long a quote is valid before it must be re-requested (US-051).
const QuoteTTL = 5 * time.Minute

// DefaultRules maps product_type → FareRules. Overridden via Deps.Rules for tests (US-052).
var DefaultRules = map[string]domain.FareRules{
	"economy": {BaseFare: 200, PerKm: 50, PerMin: 10, Currency: "USD"},
	"comfort": {BaseFare: 300, PerKm: 80, PerMin: 15, Currency: "USD"},
	"xl":      {BaseFare: 400, PerKm: 100, PerMin: 20, Currency: "USD"},
}

// Deps collects all driven ports.
type Deps struct {
	Quotes ports.QuoteRepository
	Maps   ports.MapsClient
	Demand ports.DemandEstimator // nil → surge = 1.0x
	IDs    ports.IDGen
	Clock  ports.Clock
	// Rules overrides DefaultRules when non-nil (useful for tests and future DB-backed config).
	Rules map[string]domain.FareRules
}

// PricingService provides the pricing use-cases.
type PricingService struct{ d Deps }

func NewPricingService(d Deps) *PricingService { return &PricingService{d: d} }

func (s *PricingService) rulesFor(productType string) (domain.FareRules, bool) {
	m := s.d.Rules
	if m == nil {
		m = DefaultRules
	}
	r, ok := m[productType]
	return r, ok
}

// CreateQuote fetches route metrics, computes the fare (with surge), and persists the quote
// (US-017, US-051, US-052, US-054–056).
func (s *PricingService) CreateQuote(ctx context.Context, fromLat, fromLng, toLat, toLng float64, productType string) (*domain.Quote, error) {
	rules, ok := s.rulesFor(productType)
	if !ok {
		return nil, fmt.Errorf("%w: %s", domain.ErrUnknownProduct, productType)
	}

	metrics, err := s.d.Maps.GetRoute(ctx, fromLat, fromLng, toLat, toLng)
	if err != nil {
		return nil, fmt.Errorf("maps: %w", err)
	}

	surge := 1.0
	if s.d.Demand != nil {
		count, err := s.d.Demand.NearbyDriverCount(ctx, fromLat, fromLng, productType)
		if err == nil {
			surge = domain.ComputeSurge(count)
		}
	}

	baseFare := domain.Calculate(rules, metrics.DistanceM, metrics.DurationS)

	now := s.d.Clock.Now()
	q := &domain.Quote{
		ID:              s.d.IDs.New(),
		ProductType:     productType,
		DistanceM:       metrics.DistanceM,
		DurationS:       metrics.DurationS,
		Fare:            domain.ApplySurge(baseFare, surge),
		SurgeMultiplier: surge,
		ExpiresAt:       now.Add(QuoteTTL),
		CreatedAt:       now,
	}
	if err := s.d.Quotes.Save(ctx, q, QuoteTTL); err != nil {
		return nil, fmt.Errorf("save quote: %w", err)
	}
	return q, nil
}

// ComputeFinalFare recomputes the fare from actual trip metrics (US-057–059).
// It applies the same surge that was locked in at quote time.
func (s *PricingService) ComputeFinalFare(ctx context.Context, quoteID string, actualDistanceM, actualDurationS int64) (domain.Money, error) {
	q, err := s.d.Quotes.FindByID(ctx, quoteID)
	if err != nil {
		return domain.Money{}, err
	}
	rules, ok := s.rulesFor(q.ProductType)
	if !ok {
		// Fallback: return the original quoted fare if product rules no longer exist.
		return q.Fare, nil
	}
	baseFare := domain.Calculate(rules, actualDistanceM, actualDurationS)
	return domain.ApplySurge(baseFare, q.SurgeMultiplier), nil
}

// GetQuote retrieves a quote and checks it has not expired (called by trip service on US-018).
func (s *PricingService) GetQuote(ctx context.Context, id string) (*domain.Quote, error) {
	q, err := s.d.Quotes.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if q.IsExpired(s.d.Clock.Now()) {
		return nil, domain.ErrQuoteExpired
	}
	return q, nil
}
