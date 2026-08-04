// stub is a minimal health-only server used as a placeholder for services that
// are not yet implemented. It responds 200 to /healthz and /readyz.
// Replace this binary with a real implementation as each service is built.
package main

import (
	"encoding/json"
	"math"
	"net/http"
	"os"
	"strconv"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		resp, err := http.Get("http://localhost:8080/readyz")
		if err != nil || resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		os.Exit(0)
	}

	http.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
	http.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	// /v1/route — maps stub: returns a great-circle distance and a rough
	// duration estimate (assuming ~30 km/h average) for a pickup→dropoff pair.
	http.HandleFunc("/v1/route", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		fromLat := parseFloat(q.Get("from_lat"))
		fromLng := parseFloat(q.Get("from_lng"))
		toLat := parseFloat(q.Get("to_lat"))
		toLng := parseFloat(q.Get("to_lng"))

		distanceM := int64(haversineM(fromLat, fromLng, toLat, toLng))
		durationS := int64(float64(distanceM) / (30000.0 / 3600.0)) // 30 km/h

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]int64{
			"distance_m": distanceM,
			"duration_s": durationS,
		})
	})

	if err := http.ListenAndServe(":8080", nil); err != nil {
		os.Exit(1)
	}
}

func parseFloat(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

// haversineM returns the great-circle distance in metres between two points.
func haversineM(lat1, lng1, lat2, lng2 float64) float64 {
	const earthRadiusM = 6371000.0
	rad := func(d float64) float64 { return d * math.Pi / 180 }
	dLat := rad(lat2 - lat1)
	dLng := rad(lng2 - lng1)
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(rad(lat1))*math.Cos(rad(lat2))*math.Sin(dLng/2)*math.Sin(dLng/2)
	return earthRadiusM * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}
