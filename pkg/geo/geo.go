// Package geo provides shared geospatial helpers: great-circle distance and
// Google Encoded Polyline Algorithm Format (precision 5) encode/decode. Used by
// the maps service (route polylines, distance/duration) and trip ETA recompute.
package geo

import (
	"math"
	"strings"
)

// Point is a latitude/longitude pair in decimal degrees.
type Point struct {
	Lat float64
	Lng float64
}

const earthRadiusM = 6371000.0

// HaversineM returns the great-circle distance in metres between two points.
func HaversineM(a, b Point) float64 {
	rad := func(d float64) float64 { return d * math.Pi / 180 }
	dLat := rad(b.Lat - a.Lat)
	dLng := rad(b.Lng - a.Lng)
	h := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(rad(a.Lat))*math.Cos(rad(b.Lat))*math.Sin(dLng/2)*math.Sin(dLng/2)
	return earthRadiusM * 2 * math.Atan2(math.Sqrt(h), math.Sqrt(1-h))
}

const polylinePrecision = 1e5

// EncodePolyline encodes points using the Google Encoded Polyline Algorithm
// Format with precision 5.
func EncodePolyline(points []Point) string {
	var b strings.Builder
	var prevLat, prevLng int
	for _, p := range points {
		lat := int(math.Round(p.Lat * polylinePrecision))
		lng := int(math.Round(p.Lng * polylinePrecision))
		encodeSigned(&b, lat-prevLat)
		encodeSigned(&b, lng-prevLng)
		prevLat, prevLng = lat, lng
	}
	return b.String()
}

func encodeSigned(b *strings.Builder, v int) {
	sv := v << 1
	if v < 0 {
		sv = ^sv
	}
	for sv >= 0x20 {
		b.WriteByte(byte((0x20 | (sv & 0x1f)) + 63))
		sv >>= 5
	}
	b.WriteByte(byte(sv + 63))
}

// DecodePolyline decodes a Google Encoded Polyline (precision 5) into points.
func DecodePolyline(s string) []Point {
	var points []Point
	var lat, lng int
	i := 0
	for i < len(s) {
		lat += decodeSigned(s, &i)
		lng += decodeSigned(s, &i)
		points = append(points, Point{
			Lat: float64(lat) / polylinePrecision,
			Lng: float64(lng) / polylinePrecision,
		})
	}
	return points
}

func decodeSigned(s string, i *int) int {
	shift, result := 0, 0
	for {
		b := int(s[*i]) - 63
		*i++
		result |= (b & 0x1f) << shift
		shift += 5
		if b < 0x20 {
			break
		}
	}
	if result&1 != 0 {
		return ^(result >> 1)
	}
	return result >> 1
}
