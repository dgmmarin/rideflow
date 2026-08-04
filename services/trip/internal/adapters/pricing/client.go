// Package pricing implements ports.PricingClient via HTTP calls to pricing-service.
package pricing

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"rideflow.io/trip/internal/domain"
	"rideflow.io/trip/internal/ports"
)

// Client calls the pricing service to validate and retrieve quotes.
type Client struct {
	baseURL string
	http    *http.Client
}

func NewClient(baseURL string) *Client {
	return &Client{
		baseURL: baseURL,
		http:    &http.Client{Timeout: 5 * time.Second},
	}
}

// GetFinalFare calls pricing service's internal final-fare endpoint (US-059).
func (c *Client) GetFinalFare(ctx context.Context, quoteID string, distanceM, durationS int64) (domain.Money, error) {
	url := fmt.Sprintf("%s/v1/internal/quotes/%s/final-fare", c.baseURL, quoteID)
	body, _ := json.Marshal(map[string]int64{"distance_m": distanceM, "duration_s": durationS})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return domain.Money{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return domain.Money{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return domain.Money{}, fmt.Errorf("pricing final-fare returned HTTP %d", resp.StatusCode)
	}
	var out struct {
		AmountMinor int64  `json:"amount_minor"`
		Currency    string `json:"currency"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return domain.Money{}, err
	}
	return domain.Money{AmountMinor: out.AmountMinor, Currency: out.Currency}, nil
}

func (c *Client) GetQuote(ctx context.Context, quoteID string) (*ports.QuoteInfo, error) {
	url := fmt.Sprintf("%s/v1/quotes/%s", c.baseURL, quoteID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("pricing request: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		var body struct {
			ID          string `json:"id"`
			ProductType string `json:"product_type"`
			DistanceM   int64  `json:"distance_m"`
			DurationS   int64  `json:"duration_s"`
			Fare        struct {
				AmountMinor int64  `json:"amount_minor"`
				Currency    string `json:"currency"`
			} `json:"fare"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			return nil, fmt.Errorf("decode pricing response: %w", err)
		}
		return &ports.QuoteInfo{
			ID:          body.ID,
			ProductType: body.ProductType,
			Fare:        domain.Money{AmountMinor: body.Fare.AmountMinor, Currency: body.Fare.Currency},
			DistanceM:   body.DistanceM,
			DurationS:   body.DurationS,
		}, nil
	case http.StatusNotFound:
		return nil, fmt.Errorf("quote not found")
	case http.StatusGone:
		return nil, fmt.Errorf("quote expired")
	default:
		return nil, fmt.Errorf("pricing returned HTTP %d", resp.StatusCode)
	}
}
