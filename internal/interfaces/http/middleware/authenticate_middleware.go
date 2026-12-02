package middleware

import (
	"errors"
	"strings"

	authcmd "go-api/internal/application/command/auth"
	usercmd "go-api/internal/application/command/user"
	domainuser "go-api/internal/domain/user"
	httpctx "go-api/internal/interfaces/http/context"

	"github.com/gofiber/fiber/v3"
)

type AuthenticateMiddleware struct {
	validateTokenHandler        authenticateValidateTokenHandler
	fetchUserHandler            authenticateFetchUserHandler
	createUserHandler           authenticateCreateUserHandler
	getUserByExternalIDHandler authenticateGetUserByExternalIDHandler
}

func NewAuthenticateMiddleware(
	validateTokenHandler authenticateValidateTokenHandler,
	fetchUserHandler authenticateFetchUserHandler,
	createUserHandler authenticateCreateUserHandler,
	getUserByExternalIDHandler authenticateGetUserByExternalIDHandler,
) *AuthenticateMiddleware {
	return &AuthenticateMiddleware{
		validateTokenHandler:        validateTokenHandler,
		fetchUserHandler:            fetchUserHandler,
		createUserHandler:           createUserHandler,
		getUserByExternalIDHandler: getUserByExternalIDHandler,
	}
}

func (m *AuthenticateMiddleware) Protected() fiber.Handler {
	return func(c fiber.Ctx) error {
		authHeader := c.Get("Authorization")
		if authHeader == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"message": "Missing authorization header",
			})
		}

		parts := strings.Split(authHeader, " ")
		if len(parts) != 2 {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"message": "Invalid authorization header format",
			})
		}

		if parts[0] != "Bearer" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"message": "Authorization scheme must be Bearer",
			})
		}

		tokenString := strings.TrimSpace(parts[1])
		if tokenString == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"message": "Token cannot be empty",
			})
		}

		output, err := m.validateTokenHandler.Handle(c.Context(), authcmd.ValidateTokenInput{
			Token: tokenString,
		})
		if err != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"message": "Invalid token",
			})
		}

		if output.User == nil {
			clerkID := output.Claims.UserID
			if clerkID == "" {
				clerkID = output.Claims.Subject
			}

			clerkUser, err := m.fetchUserHandler.Handle(c.Context(), clerkID)
			if err != nil {
				return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
					"message": "Service unavailable",
				})
			}

			user, err := m.createUserHandler.Handle(c.Context(), usercmd.CreateUserCommand{
				ClerkID:   clerkID,
				FirstName: clerkUser.FirstName,
				LastName:  clerkUser.LastName,
				Email:     clerkUser.Email,
				Banned:    clerkUser.Banned,
			})
			if err != nil {
				if errors.Is(err, domainuser.ErrConflict) {
					user, err = m.getUserByExternalIDHandler.Handle(c.Context(), clerkID)
					if err != nil || user == nil {
						return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
							"message": "Service unavailable",
						})
					}
				} else {
					return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
						"message": "Service unavailable",
					})
				}
			}

			output.User = user
		}

		if output.User.Banned {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"message": "User is banned",
			})
		}

		httpctx.SetUser(c, *output.User)

		return c.Next()
	}
}