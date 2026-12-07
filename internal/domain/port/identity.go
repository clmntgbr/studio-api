package port

import (
	"context"

	"github.com/golang-jwt/jwt/v5"
)

// IdentityUser is a user as the identity provider (Clerk) describes it.
type IdentityUser struct {
	ID        string
	FirstName string
	LastName  string
	Email     string
	Banned    bool
}

// IdentityProvider fetches users from the external identity provider.
type IdentityProvider interface {
	Get(ctx context.Context, clerkID string) (IdentityUser, error)
}

type TokenKeyProvider interface {
	GetKeyfunc() jwt.Keyfunc
	GetIssuer() string
}
