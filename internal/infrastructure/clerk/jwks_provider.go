package clerk

import (
	"fmt"
	"time"

	"github.com/MicahParks/keyfunc/v2"
	"github.com/golang-jwt/jwt/v5"
)

type JWKSProvider struct {
	jwks   *keyfunc.JWKS
	issuer string
}

// NewJWKSProvider verifies tokens issued by the Clerk frontend API
// (e.g. https://clerk.example.com).
func NewJWKSProvider(frontendAPI string) (*JWKSProvider, error) {
	jwksURL := fmt.Sprintf("%s/.well-known/jwks.json", frontendAPI)

	jwks, err := keyfunc.Get(jwksURL, keyfunc.Options{
		RefreshInterval: time.Hour,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch JWKS: %w", err)
	}

	return &JWKSProvider{
		jwks:   jwks,
		issuer: frontendAPI,
	}, nil
}

func (p *JWKSProvider) GetKeyfunc() jwt.Keyfunc {
	return p.jwks.Keyfunc
}

func (p *JWKSProvider) GetIssuer() string {
	return p.issuer
}

func (p *JWKSProvider) Cleanup() {
	p.jwks.EndBackground()
}
