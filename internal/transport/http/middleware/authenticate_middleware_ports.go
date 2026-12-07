package middleware

import (
	"context"

	"go-api/internal/application/auth"
	usercmd "go-api/internal/application/command/user"
	identityquery "go-api/internal/application/query/identity"
	"go-api/internal/domain/port"
	domainuser "go-api/internal/domain/user"
)

type authenticateValidateTokenHandler interface {
	Handle(ctx context.Context, input auth.ValidateTokenInput) (*auth.ValidateTokenOutput, error)
}

type authenticateFetchUserHandler interface {
	Handle(ctx context.Context, externalID string) (port.IdentityUser, error)
}

type authenticateCreateUserHandler interface {
	Handle(ctx context.Context, cmd usercmd.CreateUserCommand) (*domainuser.User, error)
}

type authenticateGetUserByExternalIDHandler interface {
	Handle(ctx context.Context, externalID string) (*domainuser.User, error)
}

// compile-time checks
var (
	_ authenticateValidateTokenHandler       = (*auth.ValidateTokenHandler)(nil)
	_ authenticateFetchUserHandler           = (*identityquery.FetchUserHandler)(nil)
	_ authenticateCreateUserHandler          = (*usercmd.CreateUserHandler)(nil)
	_ authenticateGetUserByExternalIDHandler = (*usercmd.GetUserByExternalIDHandler)(nil)
)
