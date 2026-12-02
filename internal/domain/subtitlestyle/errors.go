package subtitlestyle

import "errors"

// ErrNotFound is returned when a subtitle style does not exist for the caller.
var ErrNotFound = errors.New("subtitle style not found")
