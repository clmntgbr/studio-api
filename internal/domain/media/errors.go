package media

import "errors"

// ErrNotFound is returned when a media file does not exist.
var ErrNotFound = errors.New("media not found")

// ErrInvalidTransition is returned when a status change is not allowed from the
// media's current status.
var ErrInvalidTransition = errors.New("invalid media status transition")
