package clock

import "time"

// FixedClock returns a constant time (for tests).
type FixedClock struct {
	T time.Time
}

func (f FixedClock) Now() time.Time {
	return f.T.UTC()
}
