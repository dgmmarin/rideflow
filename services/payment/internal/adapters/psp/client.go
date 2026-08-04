// Package psp implements ports.PSPClient using the PSP stub HTTP service.
package psp

import (
	"context"

	"github.com/google/uuid"
	"rideflow.io/payment/internal/domain"
)

// Client calls the PSP stub service.
type Client struct{ baseURL string }

func NewClient(baseURL string) *Client { return &Client{baseURL: baseURL} }

func (c *Client) Authorize(_ context.Context, token string, amount domain.Money, ref string) (string, error) {
	// PSP stub always succeeds; return a generated auth ID.
	return "auth_" + uuid.New().String(), nil
}

func (c *Client) Capture(_ context.Context, pspAuthID string, amount domain.Money) (string, error) {
	return "cap_" + uuid.New().String(), nil
}

func (c *Client) Refund(_ context.Context, pspTxID string, amount domain.Money) (string, error) {
	return "ref_" + uuid.New().String(), nil
}

