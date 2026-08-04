// Package maps calls the maps service for live route metrics (ETA recompute).
package maps

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Client fetches route metrics from the maps service.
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

// Route returns the estimated duration (seconds) and the encoded polyline for the
// leg from (fromLat,fromLng) to (toLat,toLng).
func (c *Client) Route(ctx context.Context, fromLat, fromLng, toLat, toLng float64) (int64, string, error) {
	url := fmt.Sprintf("%s/v1/maps/route?from_lat=%f&from_lng=%f&to_lat=%f&to_lng=%f",
		c.baseURL, fromLat, fromLng, toLat, toLng)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, "", err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return 0, "", fmt.Errorf("maps request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, "", fmt.Errorf("maps returned HTTP %d", resp.StatusCode)
	}

	var body struct {
		DurationS int64  `json:"duration_s"`
		Polyline  string `json:"polyline"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return 0, "", fmt.Errorf("decode maps response: %w", err)
	}
	return body.DurationS, body.Polyline, nil
}
