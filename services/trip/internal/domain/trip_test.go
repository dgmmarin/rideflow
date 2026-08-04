package domain_test

import (
	"errors"
	"testing"

	"rideflow.io/trip/internal/domain"
)

func TestTransition_legal(t *testing.T) {
	tests := []struct {
		from domain.TripState
		to   domain.TripState
	}{
		{domain.TripStateRequested, domain.TripStateMatching},
		{domain.TripStateRequested, domain.TripStateCancelled},
		{domain.TripStateMatching, domain.TripStateMatched},
		{domain.TripStateMatching, domain.TripStateNoDrivers},
		{domain.TripStateMatching, domain.TripStateCancelled},
		{domain.TripStateMatched, domain.TripStateArriving},
		{domain.TripStateMatched, domain.TripStateCancelled},
		{domain.TripStateArriving, domain.TripStateInProgress},
		{domain.TripStateArriving, domain.TripStateCancelled},
		{domain.TripStateInProgress, domain.TripStateCompleted},
	}
	for _, tc := range tests {
		t.Run(string(tc.from)+"→"+string(tc.to), func(t *testing.T) {
			trip := &domain.Trip{State: tc.from}
			if err := trip.Transition(tc.to); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if trip.State != tc.to {
				t.Fatalf("state = %s, want %s", trip.State, tc.to)
			}
		})
	}
}

func TestTransition_illegal(t *testing.T) {
	tests := []struct {
		from domain.TripState
		to   domain.TripState
	}{
		{domain.TripStateRequested, domain.TripStateMatched},
		{domain.TripStateRequested, domain.TripStateCompleted},
		{domain.TripStateMatching, domain.TripStateInProgress},
		{domain.TripStateMatched, domain.TripStateMatching},
		{domain.TripStateArriving, domain.TripStateRequested},
		{domain.TripStateInProgress, domain.TripStateCancelled},
		{domain.TripStateCompleted, domain.TripStateCancelled},
		{domain.TripStateCancelled, domain.TripStateRequested},
		{domain.TripStateNoDrivers, domain.TripStateMatching},
	}
	for _, tc := range tests {
		t.Run(string(tc.from)+"→"+string(tc.to), func(t *testing.T) {
			trip := &domain.Trip{State: tc.from}
			err := trip.Transition(tc.to)
			if !errors.Is(err, domain.ErrIllegalTransition) {
				t.Fatalf("want ErrIllegalTransition, got %v", err)
			}
			if trip.State != tc.from {
				t.Fatalf("state mutated on illegal transition: got %s, want %s", trip.State, tc.from)
			}
		})
	}
}

func TestIsTerminal(t *testing.T) {
	terminal := []domain.TripState{
		domain.TripStateCompleted,
		domain.TripStateCancelled,
		domain.TripStateNoDrivers,
	}
	nonTerminal := []domain.TripState{
		domain.TripStateRequested,
		domain.TripStateMatching,
		domain.TripStateMatched,
		domain.TripStateArriving,
		domain.TripStateInProgress,
	}
	for _, s := range terminal {
		trip := &domain.Trip{State: s}
		if !trip.IsTerminal() {
			t.Errorf("state %s should be terminal", s)
		}
	}
	for _, s := range nonTerminal {
		trip := &domain.Trip{State: s}
		if trip.IsTerminal() {
			t.Errorf("state %s should not be terminal", s)
		}
	}
}

func TestIsParticipant(t *testing.T) {
	trip := &domain.Trip{RiderID: "rider-1", DriverID: "driver-1"}
	if !trip.IsParticipant("rider-1") {
		t.Error("rider should be participant")
	}
	if !trip.IsParticipant("driver-1") {
		t.Error("driver should be participant")
	}
	if trip.IsParticipant("stranger") {
		t.Error("stranger should not be participant")
	}
}
