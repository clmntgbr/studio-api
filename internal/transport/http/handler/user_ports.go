package handler

import (
	"context"

	userquery "go-api/internal/application/query/user"
	domainuser "go-api/internal/domain/user"
)

type userGetByIDHandler interface {
	Handle(ctx context.Context, q userquery.GetUserByIDQuery) (*domainuser.UserView, error)
}
