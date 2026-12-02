package port

import "time"

// Clock supplies the current time (implementations should return UTC where relevant).
type Clock interface {
	Now() time.Time
}
