// Package trips implements ports.TripClient using HTTP.
package trips

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// Client calls the trip service internal APIs.
type Client struct{ baseURL string }

func NewClient(baseURL string) *Client { return &Client{baseURL: baseURL} }

func (c *Client) StartMatching(ctx context.Context, tripID string) error {
	return c.post(ctx, "/v1/internal/trips/"+tripID+"/matching", nil)
}

func (c *Client) MatchTrip(ctx context.Context, tripID, driverID string) error {
	return c.post(ctx, "/v1/internal/trips/"+tripID+"/match", map[string]string{"driver_id": driverID})
}

func (c *Client) NoDriversFound(ctx context.Context, tripID string) error {
	return c.post(ctx, "/v1/internal/trips/"+tripID+"/no-drivers", nil)
}

func (c *Client) post(ctx context.Context, path string, body any) error {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("trip service %s: status %d", path, resp.StatusCode)
	}
	return nil
}
