package domain

import (
	"errors"
	"time"
)

var ErrInvalidPosition = errors.New("invalid lat/lon")

type ProductType string

const (
	ProductTypeX     ProductType = "X"
	ProductTypeXL    ProductType = "XL"
	ProductTypeBlack ProductType = "BLACK"
)

// DriverPosition is the value object for a driver's reported GPS position.
type DriverPosition struct {
	DriverID    string
	ProductType ProductType
	Lat         float64
	Lon         float64
	LastSeen    time.Time
}

// NewDriverPosition validates coordinates and builds a DriverPosition.
func NewDriverPosition(driverID string, pt ProductType, lat, lon float64, now time.Time) (*DriverPosition, error) {
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return nil, ErrInvalidPosition
	}
	return &DriverPosition{
		DriverID:    driverID,
		ProductType: pt,
		Lat:         lat,
		Lon:         lon,
		LastSeen:    now,
	}, nil
}
