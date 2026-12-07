package write

import (
	domainuser "go-api/internal/domain/user"
	"go-api/internal/infrastructure/persistence/model"
)

func userModelFromDomain(u *domainuser.User) *model.UserModel {
	return &model.UserModel{
		ID:        u.ID,
		ClerkID:   u.ClerkID,
		FirstName: u.FirstName,
		LastName:  u.LastName,
		Banned:    u.Banned,
		Email:     u.Email,
		CreatedAt: u.CreatedAt,
		UpdatedAt: u.UpdatedAt,
	}
}

func userDomainFromModel(m *model.UserModel) *domainuser.User {
	return &domainuser.User{
		ID:        m.ID,
		ClerkID:   m.ClerkID,
		FirstName: m.FirstName,
		LastName:  m.LastName,
		Banned:    m.Banned,
		Email:     m.Email,
		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
	}
}
