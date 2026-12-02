package media

import "errors"

// ErrNotFound is returned when a media file does not exist.
var ErrNotFound = errors.New("media not found")
