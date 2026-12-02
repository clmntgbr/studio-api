package detection

import "errors"

// ErrNotFound is returned when a detection override or related resource does not exist.
var ErrNotFound = errors.New("override not found")
