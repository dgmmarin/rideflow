// Package maps implements ports.MapsClient against the maps HTTP service.
package maps

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"rideflow.io/pricing/internal/ports"
)

// Client calls the maps service to retrieve route metrics.
type Client struct {
	baseURL string
	http    *http.Client
}

// NewClient creates a maps client pointing at baseURL (e.g. "http://maps:8080").
func NewClient(baseURL string) *Client {
	return &Client{
		baseURL: baseURL,
		http:    &http.Client{Timeout: 5 * time.Second},
	}
}

// GetRoute fetches distance (metres) and duration (seconds) for a pickup→dropoff pair.
func (c *Client) GetRoute(ctx context.Context, fromLat, fromLng, toLat, toLng float64) (*ports.RouteMetrics, error) {
	url := fmt.Sprintf("%s/v1/maps/route?from_lat=%f&from_lng=%f&to_lat=%f&to_lng=%f",
		c.baseURL, fromLat, fromLng, toLat, toLng)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("maps request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("maps returned HTTP %d", resp.StatusCode)
	}

	var body struct {
		DistanceM int64 `json:"distance_m"`
		DurationS int64 `json:"duration_s"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("decode maps response: %w", err)
	}
	return &ports.RouteMetrics{DistanceM: body.DistanceM, DurationS: body.DurationS}, nil
}
