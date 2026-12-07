package port

import "context"

// URLValidator rejects URLs the platform must not fetch (non-http(s) schemes,
// private, loopback or link-local hosts).
type URLValidator interface {
	Validate(ctx context.Context, rawURL string) error
}
