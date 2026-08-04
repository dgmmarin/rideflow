// Package rating implements ports.RatingClient via HTTP calls to the rating service.
package rating

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Client calls the rating service to check driver reputation.
type Client struct {
	baseURL string
	http    *http.Client
}

func NewClient(baseURL string) *Client {
	return &Client{baseURL: baseURL, http: &http.Client{Timeout: 3 * time.Second}}
}

// MeetsThreshold returns true if the driver's reputation qualifies for matching (US-076).
// Returns true on any error (fail-open) to prevent new drivers from being excluded.
func (c *Client) MeetsThreshold(ctx context.Context, driverID string) (bool, error) {
	url := fmt.Sprintf("%s/v1/internal/users/%s/reputation", c.baseURL, driverID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return true, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return true, err // fail-open
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return true, nil // fail-open
	}
	var body struct {
		AverageScore float64 `json:"average_score"`
		Count        int     `json:"count"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return true, err
	}
	// New drivers (count < 3) always pass.
	if body.Count < 3 {
		return true, nil
	}
	return body.AverageScore >= 3.0, nil
}
