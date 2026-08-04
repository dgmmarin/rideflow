// Package ports — stdlib implementations of Clock, IDGen, and OTPCodeGen.
package ports

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"time"

	"github.com/google/uuid"
)

// RealClock delegates to time.Now.
type RealClock struct{}

func (RealClock) Now() time.Time { return time.Now().UTC() }

// UUIDv7Gen generates time-sorted UUIDv7 identifiers.
type UUIDv7Gen struct{}

func (UUIDv7Gen) New() string {
	id, err := uuid.NewV7()
	if err != nil {
		// uuid.NewV7 only fails on rand read failure; panic is acceptable here.
		panic(fmt.Sprintf("uuid.NewV7: %v", err))
	}
	return id.String()
}

// RandCodeGen generates a cryptographically random 6-digit OTP code.
type RandCodeGen struct{}

func (RandCodeGen) Generate() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic(fmt.Sprintf("rand.Int: %v", err))
	}
	return fmt.Sprintf("%06d", n.Int64())
}
