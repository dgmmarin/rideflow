package ports

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

type RealClock struct{}

func (RealClock) Now() time.Time { return time.Now().UTC() }

type UUIDv7Gen struct{}

func (UUIDv7Gen) New() string {
	id, err := uuid.NewV7()
	if err != nil {
		panic(fmt.Sprintf("uuid.NewV7: %v", err))
	}
	return id.String()
}
