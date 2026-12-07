// Package httpctx stores request-scoped values on the Fiber context.
package httpctx

import (
	"errors"

	domainuser "go-api/internal/domain/user"

	"github.com/gofiber/fiber/v3"
)

// userKey is unexported so no other package can read or overwrite the user
// with a colliding Locals key.
type userKey struct{}

// ErrNoUser means the request reached a handler without an authenticated user:
// the route is not behind the authentication middleware.
var ErrNoUser = errors.New("no authenticated user in request context")

// GetUser returns the user set by the authentication middleware.
func GetUser(c fiber.Ctx) (*domainuser.User, error) {
	user, ok := c.Locals(userKey{}).(*domainuser.User)
	if !ok || user == nil {
		return nil, ErrNoUser
	}
	return user, nil
}

// SetUser stores the authenticated user for the rest of the request.
func SetUser(c fiber.Ctx, user domainuser.User) {
	c.Locals(userKey{}, &user)
}
