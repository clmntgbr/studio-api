package middleware

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"

	"go-api/internal/application/auth"
	usercmd "go-api/internal/application/command/user"
	"go-api/internal/domain/port"
	domainuser "go-api/internal/domain/user"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

type mockValidateToken struct {
	out *auth.ValidateTokenOutput
	err error
}

func (m *mockValidateToken) Handle(_ context.Context, _ auth.ValidateTokenInput) (*auth.ValidateTokenOutput, error) {
	return m.out, m.err
}

type mockFetchUser struct {
	user port.IdentityUser
	err  error
}

func (m *mockFetchUser) Handle(_ context.Context, _ string) (port.IdentityUser, error) {
	return m.user, m.err
}

type mockCreateUser struct {
	user *domainuser.User
	err  error
}

func (m *mockCreateUser) Handle(_ context.Context, _ usercmd.CreateUserCommand) (*domainuser.User, error) {
	return m.user, m.err
}

type mockGetUserByExternalID struct {
	user *domainuser.User
	err  error
}

func (m *mockGetUserByExternalID) Handle(_ context.Context, _ string) (*domainuser.User, error) {
	return m.user, m.err
}

func TestAuthenticateMiddleware_Protected_InvalidToken(t *testing.T) {
	mw := NewAuthenticateMiddleware(
		&mockValidateToken{err: errors.New("invalid token")},
		&mockFetchUser{},
		&mockCreateUser{},
		&mockGetUserByExternalID{},
	)

	app := fiber.New()
	app.Get("/protected", mw.Protected(), func(c fiber.Ctx) error {
		return c.SendStatus(fiber.StatusOK)
	})

	req, _ := http.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer bad")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != fiber.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
}

func TestAuthenticateMiddleware_Protected_FetchUserFailure(t *testing.T) {
	mw := NewAuthenticateMiddleware(
		&mockValidateToken{out: &auth.ValidateTokenOutput{
			User:   nil,
			Claims: &auth.JWTClaims{UserID: "user_1"},
		}},
		&mockFetchUser{err: errors.New("clerk down")},
		&mockCreateUser{},
		&mockGetUserByExternalID{},
	)

	app := fiber.New()
	app.Get("/protected", mw.Protected(), func(c fiber.Ctx) error {
		return c.SendStatus(fiber.StatusOK)
	})

	req, _ := http.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer good")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != fiber.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", resp.StatusCode)
	}
}

func TestAuthenticateMiddleware_Protected_CreateConflictRefetch(t *testing.T) {
	existing := &domainuser.User{
		ID:      uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		ClerkID: "user_1",
		Email:   "a@example.com",
	}
	mw := NewAuthenticateMiddleware(
		&mockValidateToken{out: &auth.ValidateTokenOutput{
			User:   nil,
			Claims: &auth.JWTClaims{UserID: "user_1"},
		}},
		&mockFetchUser{user: port.IdentityUser{Email: "a@example.com"}},
		&mockCreateUser{err: domainuser.ErrConflict},
		&mockGetUserByExternalID{user: existing},
	)

	app := fiber.New()
	app.Get("/protected", mw.Protected(), func(c fiber.Ctx) error {
		return c.SendStatus(fiber.StatusOK)
	})

	req, _ := http.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer good")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("status = %d body=%s, want 200", resp.StatusCode, string(body))
	}
}
