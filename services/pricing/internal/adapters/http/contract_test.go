package http_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	pricinghttp "rideflow.io/pricing/internal/adapters/http"
	"rideflow.io/pricing/internal/domain"
	"rideflow.io/pkg/oapitest"
)

func pricingSpecPath() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "../../../../../api/openapi/pricing-service.yaml")
}

func newPricingMux(svc pricinghttp.PricingSvc) http.Handler {
	h := pricinghttp.NewHandler(svc, &fakeHealth{})
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/quotes", h.CreateQuote)
	return mux
}

// contractQuote returns a quote that satisfies all required spec fields.
func contractQuote() *domain.Quote {
	return &domain.Quote{
		ID:              "a1b2c3d4-0000-0000-0000-000000000099",
		ProductType:     "economy",
		DistanceM:       4200,
		DurationS:       720,
		Fare:            domain.Money{AmountMinor: 1250, Currency: "USD"},
		SurgeMultiplier: 1.0,
		ExpiresAt:       time.Now().Add(5 * time.Minute),
	}
}

// TestContract_CreateQuote_200 verifies the 200 response body matches the Quote schema.
func TestContract_CreateQuote_200(t *testing.T) {
	v := oapitest.New(t, pricingSpecPath())
	srv := httptest.NewServer(newPricingMux(&fakeSvc{quote: contractQuote()}))
	defer srv.Close()

	body := `{"pickup":{"lat":37.77,"lng":-122.41},"dropoff":{"lat":37.80,"lng":-122.27},"product_type":"economy"}`
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/v1/quotes", bytes.NewBufferString(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-User-ID", "user-1")

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { resp.Body.Close() })

	specReq, _ := http.NewRequest(http.MethodPost, v.URL("/quotes"), nil)
	v.ValidateResponse(t, specReq, resp)
}
