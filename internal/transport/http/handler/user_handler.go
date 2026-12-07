package handler

import (
	userquery "go-api/internal/application/query/user"
	"go-api/internal/transport/http/httpctx"
	"go-api/internal/transport/http/httperr"
	"go-api/internal/transport/http/presenter"

	"github.com/gofiber/fiber/v3"
)

type UserHandler struct {
	getUserByIDHandler userGetByIDHandler
}

func NewUserHandler(getUserByIDHandler userGetByIDHandler) *UserHandler {
	return &UserHandler{getUserByIDHandler: getUserByIDHandler}
}

func (h *UserHandler) GetUser(c fiber.Ctx) error {
	user, err := httpctx.GetUser(c)
	if err != nil {
		return err
	}

	view, err := h.getUserByIDHandler.Handle(c.Context(), userquery.GetUserByIDQuery{ID: user.ID})
	if err != nil {
		return httperr.Fail(err, "Failed to get user")
	}

	return c.Status(fiber.StatusOK).JSON(presenter.NewUserDetailResponseFromView(*view))
}
