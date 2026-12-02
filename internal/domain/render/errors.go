package render

import "errors"

// ErrNotFound is returned when a render job does not exist.
var ErrNotFound = errors.New("render not found")
