package clock

import (
	"time"

	"go-api/internal/domain/port"
)

// RealClock uses the system clock.
type RealClock struct{}

func (RealClock) Now() time.Time {
	return time.Now().UTC()
}

var _ port.Clock = RealClock{}
