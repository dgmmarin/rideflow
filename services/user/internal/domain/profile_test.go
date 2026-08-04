package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"rideflow.io/user/internal/domain"
)

func TestDriverStatus_Values(t *testing.T) {
	// Ensure the status constants are what the OpenAPI spec declares.
	tests := []struct {
		status domain.DriverStatus
		want   string
	}{
		{domain.DriverStatusPending, "pending"},
		{domain.DriverStatusApproved, "approved"},
		{domain.DriverStatusSuspended, "suspended"},
	}
	for _, tc := range tests {
		t.Run(tc.want, func(t *testing.T) {
			assert.Equal(t, tc.want, string(tc.status))
		})
	}
}

func TestProductType_Values(t *testing.T) {
	tests := []struct {
		pt   domain.ProductType
		want string
	}{
		{domain.ProductEconomy, "economy"},
		{domain.ProductComfort, "comfort"},
		{domain.ProductXL, "xl"},
	}
	for _, tc := range tests {
		t.Run(tc.want, func(t *testing.T) {
			assert.Equal(t, tc.want, string(tc.pt))
		})
	}
}
