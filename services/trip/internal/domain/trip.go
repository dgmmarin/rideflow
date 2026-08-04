package domain

import (
	"errors"
	"fmt"
	"time"
)

var (
	ErrIllegalTransition = errors.New("illegal state transition")
	ErrTripNotFound      = errors.New("trip not found")
	ErrQuoteInvalid      = errors.New("quote invalid or expired")
	ErrForbidden         = errors.New("not a participant")
)

// CancellationFeeMinor is charged in minor currency units when a rider cancels
// after a driver has been assigned (MATCHED or ARRIVING state).
const CancellationFeeMinor int64 = 200

// TripState is the state machine node.
type TripState string

const (
	TripStateRequested  TripState = "REQUESTED"
	TripStateMatching   TripState = "MATCHING"
	TripStateMatched    TripState = "MATCHED"
	TripStateArriving   TripState = "ARRIVING"
	TripStateInProgress TripState = "IN_PROGRESS"
	TripStateCompleted  TripState = "COMPLETED"
	TripStateCancelled  TripState = "CANCELLED"
	TripStateNoDrivers  TripState = "NO_DRIVERS"
)

// allowedTransitions is the authoritative state machine definition.
var allowedTransitions = map[TripState][]TripState{
	TripStateRequested:  {TripStateMatching, TripStateCancelled},
	TripStateMatching:   {TripStateMatched, TripStateNoDrivers, TripStateCancelled},
	TripStateMatched:    {TripStateArriving, TripStateCancelled},
	TripStateArriving:   {TripStateInProgress, TripStateCancelled},
	TripStateInProgress: {TripStateCompleted},
}

// Location is a geographic point.
type Location struct {
	Lat float64
	Lng float64
}

// Money is an amount in minor units with an ISO-4217 currency code.
type Money struct {
	AmountMinor int64
	Currency    string
}

// Trip is the aggregate for the ride lifecycle.
type Trip struct {
	ID          string
	RiderID     string
	DriverID    string // empty until MATCHED
	State       TripState
	Pickup      Location
	Dropoff     Location
	ProductType string
	QuoteID     string
	QuotedFare  Money
	FinalFare   Money // non-zero only when COMPLETED or CANCELLED (fee)
	DistanceM   int64 // from quote, used for final fare computation
	DurationS   int64 // from quote, used for final fare computation
	RequestedAt time.Time
}

// Transition advances the trip to the next state.
// Returns ErrIllegalTransition if the move is not in the state machine.
func (t *Trip) Transition(to TripState) error {
	for _, allowed := range allowedTransitions[t.State] {
		if allowed == to {
			t.State = to
			return nil
		}
	}
	return fmt.Errorf("%w: %s → %s", ErrIllegalTransition, t.State, to)
}

// IsTerminal reports whether the trip has reached an end state.
func (t *Trip) IsTerminal() bool {
	switch t.State {
	case TripStateCompleted, TripStateCancelled, TripStateNoDrivers:
		return true
	}
	return false
}

// IsParticipant returns true if userID is the rider or the assigned driver.
func (t *Trip) IsParticipant(userID string) bool {
	return userID == t.RiderID || (t.DriverID != "" && userID == t.DriverID)
}

// TripEvent is one record in the append-only event log (used by US-038).
type TripEvent struct {
	ID      string
	TripID  string
	Type    string
	Payload []byte // JSON
	At      time.Time
}
