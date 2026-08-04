// Package domain contains the user-service entities.
package domain

import (
	"errors"
	"time"
)

var (
	ErrDriverProfileExists = errors.New("driver profile already exists")
	ErrNotFound            = errors.New("not found")
	ErrForbidden           = errors.New("forbidden")
)

// Role enumerates the possible user roles.
type Role string

const (
	RoleRider  Role = "rider"
	RoleDriver Role = "driver"
	RoleAdmin  Role = "admin"
)

// Profile is the root aggregate for a user.
type Profile struct {
	ID          string
	DisplayName string
	Phone       string
	Role        Role
	CreatedAt   time.Time
}

// DriverStatus is the lifecycle state of a driver profile.
type DriverStatus string

const (
	DriverStatusPending   DriverStatus = "pending"
	DriverStatusApproved  DriverStatus = "approved"
	DriverStatusSuspended DriverStatus = "suspended"
)

// DriverProfile is the extension record for users who drive.
type DriverProfile struct {
	ProfileID string
	Status    DriverStatus
	RatingAvg *float64 // nil until first rating
}

// ProductType classifies vehicle/trip quality.
type ProductType string

const (
	ProductEconomy ProductType = "economy"
	ProductComfort ProductType = "comfort"
	ProductXL      ProductType = "xl"
)

// Vehicle belongs to a driver profile.
type Vehicle struct {
	ID          string
	DriverID    string
	Plate       string
	ProductType ProductType
}

// DocumentStatus tracks the lifecycle of a submitted document.
type DocumentStatus string

const (
	DocumentPending  DocumentStatus = "pending"
	DocumentApproved DocumentStatus = "approved"
	DocumentRejected DocumentStatus = "rejected"
	DocumentExpired  DocumentStatus = "expired"
)

// Document is a driver's uploaded compliance document.
type Document struct {
	ID         string
	DriverID   string
	Type       string // "license" | "registration" | "insurance"
	FileURL    string
	Status     DocumentStatus
	ExpiresAt  *time.Time
	ReviewedBy string
	ReviewedAt *time.Time
	CreatedAt  time.Time
}

// RequiredDocumentTypes is the set of types that must all be approved for DriverApproved.
var RequiredDocumentTypes = []string{"license", "registration", "insurance"}

var ErrDocumentNotFound = errors.New("document not found")
