// Package app contains the trip-service use-cases.
package app

import (
	"context"
	"encoding/json"
	"fmt"

	"rideflow.io/trip/internal/domain"
	"rideflow.io/trip/internal/ports"
)

// Deps collects all driven ports.
type Deps struct {
	Trips   ports.TripRepository
	Pricing ports.PricingClient
	Events  ports.EventPublisher
	IDs     ports.IDGen
	Clock   ports.Clock
}

// TripService provides the trip lifecycle use-cases.
type TripService struct{ d Deps }

func NewTripService(d Deps) *TripService { return &TripService{d: d} }

// CreateTrip validates the quote, creates a trip in REQUESTED state, and emits TripRequested (US-018).
func (s *TripService) CreateTrip(ctx context.Context, riderID, quoteID string, pickup, dropoff domain.Location) (*domain.Trip, error) {
	quote, err := s.d.Pricing.GetQuote(ctx, quoteID)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", domain.ErrQuoteInvalid, err.Error())
	}

	now := s.d.Clock.Now()
	trip := &domain.Trip{
		ID:          s.d.IDs.New(),
		RiderID:     riderID,
		State:       domain.TripStateRequested,
		Pickup:      pickup,
		Dropoff:     dropoff,
		ProductType: quote.ProductType,
		QuoteID:     quoteID,
		QuotedFare:  quote.Fare,
		DistanceM:   quote.DistanceM,
		DurationS:   quote.DurationS,
		RequestedAt: now,
	}

	if err := s.d.Trips.Create(ctx, trip); err != nil {
		return nil, fmt.Errorf("persist trip: %w", err)
	}

	eventPayload, _ := json.Marshal(map[string]any{
		"trip_id":      trip.ID,
		"rider_id":     riderID,
		"pickup_lat":   pickup.Lat,
		"pickup_lng":   pickup.Lng,
		"product_type": trip.ProductType,
	})
	ev := &domain.TripEvent{
		ID:      s.d.IDs.New(),
		TripID:  trip.ID,
		Type:    "TripRequested",
		Payload: eventPayload,
		At:      now,
	}
	if err := s.d.Trips.AppendEvent(ctx, ev); err != nil {
		return nil, fmt.Errorf("append event: %w", err)
	}
	_ = s.d.Events.Publish(ctx, "trip.requested", eventPayload)

	return trip, nil
}

// GetTripEvents returns the ordered event log for a trip (US-038).
func (s *TripService) GetTripEvents(ctx context.Context, tripID, callerID string) ([]*domain.TripEvent, error) {
	trip, err := s.d.Trips.FindByID(ctx, tripID)
	if err != nil {
		return nil, err
	}
	if !trip.IsParticipant(callerID) {
		return nil, domain.ErrForbidden
	}
	return s.d.Trips.ListEvents(ctx, tripID)
}

// GetTrip retrieves a trip. Returns ErrForbidden if callerID is not a participant.
func (s *TripService) GetTrip(ctx context.Context, tripID, callerID string) (*domain.Trip, error) {
	trip, err := s.d.Trips.FindByID(ctx, tripID)
	if err != nil {
		return nil, err
	}
	if !trip.IsParticipant(callerID) {
		return nil, domain.ErrForbidden
	}
	return trip, nil
}

// StartMatching transitions REQUESTED → MATCHING without a participant check (system use).
func (s *TripService) StartMatching(ctx context.Context, tripID string) (*domain.Trip, error) {
	trip, err := s.d.Trips.FindByID(ctx, tripID)
	if err != nil {
		return nil, err
	}
	if err := trip.Transition(domain.TripStateMatching); err != nil {
		return nil, err
	}
	if err := s.d.Trips.Update(ctx, trip); err != nil {
		return nil, fmt.Errorf("persist trip: %w", err)
	}
	pb, _ := json.Marshal(map[string]string{"trip_id": tripID})
	ev := &domain.TripEvent{
		ID: s.d.IDs.New(), TripID: tripID, Type: "TripMatching",
		Payload: pb, At: s.d.Clock.Now(),
	}
	_ = s.d.Trips.AppendEvent(ctx, ev)
	_ = s.d.Events.Publish(ctx, "trip.TripMatching", pb)
	return trip, nil
}

// MatchTrip transitions MATCHING → MATCHED and assigns the driver (system use).
func (s *TripService) MatchTrip(ctx context.Context, tripID, driverID string) (*domain.Trip, error) {
	trip, err := s.d.Trips.FindByID(ctx, tripID)
	if err != nil {
		return nil, err
	}
	if err := trip.Transition(domain.TripStateMatched); err != nil {
		return nil, err
	}
	trip.DriverID = driverID
	if err := s.d.Trips.Update(ctx, trip); err != nil {
		return nil, fmt.Errorf("persist trip: %w", err)
	}
	pb, _ := json.Marshal(map[string]any{"trip_id": tripID, "driver_id": driverID})
	ev := &domain.TripEvent{
		ID: s.d.IDs.New(), TripID: tripID, Type: "TripMatched",
		Payload: pb, At: s.d.Clock.Now(),
	}
	_ = s.d.Trips.AppendEvent(ctx, ev)
	_ = s.d.Events.Publish(ctx, "trip.TripMatched", pb)
	return trip, nil
}

// NoDriversFound transitions MATCHING → NO_DRIVERS (system use).
func (s *TripService) NoDriversFound(ctx context.Context, tripID string) (*domain.Trip, error) {
	trip, err := s.d.Trips.FindByID(ctx, tripID)
	if err != nil {
		return nil, err
	}
	if err := trip.Transition(domain.TripStateNoDrivers); err != nil {
		return nil, err
	}
	if err := s.d.Trips.Update(ctx, trip); err != nil {
		return nil, fmt.Errorf("persist trip: %w", err)
	}
	pb, _ := json.Marshal(map[string]string{"trip_id": tripID})
	ev := &domain.TripEvent{
		ID: s.d.IDs.New(), TripID: tripID, Type: "TripNoDrivers",
		Payload: pb, At: s.d.Clock.Now(),
	}
	_ = s.d.Trips.AppendEvent(ctx, ev)
	_ = s.d.Events.Publish(ctx, "trip.TripNoDrivers", pb)
	return trip, nil
}

// CompleteTrip transitions IN_PROGRESS → COMPLETED and records the final fare (US-036, US-057–059).
func (s *TripService) CompleteTrip(ctx context.Context, tripID, actorID string) (*domain.Trip, error) {
	trip, err := s.d.Trips.FindByID(ctx, tripID)
	if err != nil {
		return nil, err
	}
	if !trip.IsParticipant(actorID) {
		return nil, domain.ErrForbidden
	}
	if err := trip.Transition(domain.TripStateCompleted); err != nil {
		return nil, err
	}
	// Fetch final fare from pricing service using actual (or quoted) route metrics.
	finalFare, err := s.d.Pricing.GetFinalFare(ctx, trip.QuoteID, trip.DistanceM, trip.DurationS)
	if err != nil {
		finalFare = trip.QuotedFare // fallback: use quoted fare if pricing is unavailable
	}
	trip.FinalFare = finalFare
	if err := s.d.Trips.Update(ctx, trip); err != nil {
		return nil, fmt.Errorf("persist trip: %w", err)
	}
	pb, _ := json.Marshal(map[string]any{
		"trip_id":          tripID,
		"final_fare_minor": trip.FinalFare.AmountMinor,
		"currency":         trip.FinalFare.Currency,
	})
	ev := &domain.TripEvent{
		ID: s.d.IDs.New(), TripID: tripID, Type: "TripCompleted",
		Payload: pb, At: s.d.Clock.Now(),
	}
	_ = s.d.Trips.AppendEvent(ctx, ev)
	_ = s.d.Events.Publish(ctx, "trip.TripCompleted", pb)
	return trip, nil
}

// CancelTrip transitions the trip to CANCELLED (US-043–046).
// A cancellation fee applies when the rider cancels after a driver is assigned.
func (s *TripService) CancelTrip(ctx context.Context, tripID, actorID string) (*domain.Trip, error) {
	trip, err := s.d.Trips.FindByID(ctx, tripID)
	if err != nil {
		return nil, err
	}
	if !trip.IsParticipant(actorID) {
		return nil, domain.ErrForbidden
	}
	fee := domain.Money{}
	if actorID == trip.RiderID &&
		(trip.State == domain.TripStateMatched || trip.State == domain.TripStateArriving) {
		fee = domain.Money{AmountMinor: domain.CancellationFeeMinor, Currency: trip.QuotedFare.Currency}
	}
	if err := trip.Transition(domain.TripStateCancelled); err != nil {
		return nil, err
	}
	trip.FinalFare = fee
	if err := s.d.Trips.Update(ctx, trip); err != nil {
		return nil, fmt.Errorf("persist trip: %w", err)
	}
	pb, _ := json.Marshal(map[string]any{
		"trip_id":      tripID,
		"cancelled_by": actorID,
		"fee_minor":    fee.AmountMinor,
		"currency":     fee.Currency,
	})
	ev := &domain.TripEvent{
		ID: s.d.IDs.New(), TripID: tripID, Type: "TripCancelled",
		Payload: pb, At: s.d.Clock.Now(),
	}
	_ = s.d.Trips.AppendEvent(ctx, ev)
	_ = s.d.Events.Publish(ctx, "trip.TripCancelled", pb)
	return trip, nil
}

// Advance transitions a trip to the given target state. Used by driver-action handlers (US-034–036).
func (s *TripService) Advance(ctx context.Context, tripID, actorID string, to domain.TripState, eventType string, extra map[string]any) (*domain.Trip, error) {
	trip, err := s.d.Trips.FindByID(ctx, tripID)
	if err != nil {
		return nil, err
	}
	if !trip.IsParticipant(actorID) {
		return nil, domain.ErrForbidden
	}

	if err := trip.Transition(to); err != nil {
		return nil, err
	}

	if err := s.d.Trips.Update(ctx, trip); err != nil {
		return nil, fmt.Errorf("persist trip: %w", err)
	}

	payload := map[string]any{"trip_id": tripID}
	for k, v := range extra {
		payload[k] = v
	}
	pb, _ := json.Marshal(payload)
	now := s.d.Clock.Now()
	ev := &domain.TripEvent{
		ID:      s.d.IDs.New(),
		TripID:  tripID,
		Type:    eventType,
		Payload: pb,
		At:      now,
	}
	if err := s.d.Trips.AppendEvent(ctx, ev); err != nil {
		return nil, fmt.Errorf("append event: %w", err)
	}
	_ = s.d.Events.Publish(ctx, "trip."+eventType, pb)

	return trip, nil
}
