// Package location implements ports.DemandEstimator by querying the location service.
package location

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

const searchRadius = 5.0 // km

// Client estimates nearby driver demand via the location service.
type Client struct {
	baseURL string
	http    *http.Client
}

func NewClient(baseURL string) *Client {
	return &Client{baseURL: baseURL, http: &http.Client{Timeout: 3 * time.Second}}
}

// NearbyDriverCount returns how many drivers are available near the coordinate.
func (c *Client) NearbyDriverCount(ctx context.Context, lat, lng float64, productType string) (int, error) {
	u, _ := url.Parse(c.baseURL + "/v1/drivers/nearby")
	q := u.Query()
	q.Set("lat", fmt.Sprintf("%f", lat))
	q.Set("lon", fmt.Sprintf("%f", lng))
	q.Set("radius", fmt.Sprintf("%f", searchRadius))
	q.Set("product_type", productType)
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return 0, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, nil // treat as 0 drivers on failure so surge applies
	}
	var body struct {
		Drivers []any `json:"drivers"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return 0, nil
	}
	return len(body.Drivers), nil
}
