package middleware

import (
	"context"

	authcmd "go-api/internal/application/command/auth"
	identitycmd "go-api/internal/application/command/identity"
	usercmd "go-api/internal/application/command/user"
	"go-api/internal/domain/port"
	domainuser "go-api/internal/domain/user"
)

type authenticateValidateTokenHandler interface {
	Handle(ctx context.Context, input authcmd.ValidateTokenInput) (*authcmd.ValidateTokenOutput, error)
}

type authenticateFetchUserHandler interface {
	Handle(ctx context.Context, externalID string) (port.ClerkUser, error)
}

type authenticateCreateUserHandler interface {
	Handle(ctx context.Context, cmd usercmd.CreateUserCommand) (*domainuser.User, error)
}

type authenticateGetUserByExternalIDHandler interface {
	Handle(ctx context.Context, externalID string) (*domainuser.User, error)
}

// compile-time checks
var (
	_ authenticateValidateTokenHandler       = (*authcmd.ValidateTokenHandler)(nil)
	_ authenticateFetchUserHandler           = (*identitycmd.FetchUserHandler)(nil)
	_ authenticateCreateUserHandler          = (*usercmd.CreateUserHandler)(nil)
	_ authenticateGetUserByExternalIDHandler = (*usercmd.GetUserByExternalIDHandler)(nil)
)
