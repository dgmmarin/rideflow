// Package location implements ports.LocationClient using HTTP.
package location

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"rideflow.io/matching/internal/ports"
)

// Client calls the location service.
type Client struct{ baseURL string }

func NewClient(baseURL string) *Client { return &Client{baseURL: baseURL} }

func (c *Client) NearbyDrivers(ctx context.Context, lat, lng float64, radiusKm float64, productType string) ([]ports.Candidate, error) {
	q := url.Values{}
	q.Set("lat", strconv.FormatFloat(lat, 'f', 6, 64))
	q.Set("lon", strconv.FormatFloat(lng, 'f', 6, 64))
	q.Set("radius", strconv.FormatFloat(radiusKm, 'f', 2, 64))
	q.Set("product_type", productType)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.baseURL+"/v1/drivers/nearby?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("location service: status %d", resp.StatusCode)
	}

	var result struct {
		Drivers []struct {
			DriverID   string  `json:"driver_id"`
			DistanceKm float64 `json:"distance_km"`
		} `json:"drivers"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	out := make([]ports.Candidate, len(result.Drivers))
	for i, d := range result.Drivers {
		out[i] = ports.Candidate{DriverID: d.DriverID, DistanceKm: d.DistanceKm}
	}
	return out, nil
}
