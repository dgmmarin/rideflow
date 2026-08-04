package domain_test

import (
	"testing"
	"time"

	"rideflow.io/pricing/internal/domain"
)

func TestCalculate(t *testing.T) {
	rules := domain.FareRules{BaseFare: 200, PerKm: 50, PerMin: 10, Currency: "USD"}
	tests := []struct {
		name      string
		distanceM int64
		durationS int64
		wantCents int64
	}{
		{"zero route", 0, 0, 200},
		{"5 km 12 min", 5000, 720, 570},      // 200 + 5*50 + 12*10
		{"1 km exactly", 1000, 60, 260},      // 200 + 50 + 10
		{"1.5 km 1.5 min", 1500, 90, 290},    // 200 + 75 + 15
		{"rounding: 1.333 km", 1333, 0, 267}, // 200 + round(1.333*50)=round(66.65)=67
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := domain.Calculate(rules, tc.distanceM, tc.durationS)
			if got.AmountMinor != tc.wantCents {
				t.Fatalf("Calculate(%d m, %d s) = %d, want %d", tc.distanceM, tc.durationS, got.AmountMinor, tc.wantCents)
			}
			if got.Currency != "USD" {
				t.Fatalf("currency = %s, want USD", got.Currency)
			}
		})
	}
}

func TestIsExpired(t *testing.T) {
	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	q := &domain.Quote{ExpiresAt: base}

	if q.IsExpired(base.Add(-time.Second)) {
		t.Fatal("should not be expired 1s before ExpiresAt")
	}
	if !q.IsExpired(base.Add(time.Second)) {
		t.Fatal("should be expired 1s after ExpiresAt")
	}
}
