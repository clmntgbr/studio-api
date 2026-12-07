package centrifugo

// Options is the Centrifugo configuration the adapters need.
type Options struct {
	// APIURL is the server HTTP API base URL (publish).
	APIURL string
	APIKey string
	// TokenSecret signs the client connection JWTs.
	TokenSecret string
	// PublicWSURL is the WebSocket URL returned to browsers.
	PublicWSURL string
}
