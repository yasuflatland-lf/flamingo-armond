package auth

import (
	"context"

	"github.com/rotisserie/eris"

	"backend/internal/domain"
)

// Exported so the composition root can widen repositories and preserve the component boundary.
type RoleChecker interface {
	HasRole(ctx context.Context, userID domain.UserID, roleName domain.RoleName) (bool, error)
}

type Service struct {
	userRoles RoleChecker
}

func NewService(userRoles RoleChecker) *Service {
	return &Service{userRoles: userRoles}
}

func (s *Service) IsAdmin(ctx context.Context, userID domain.UserID) (bool, error) {
	ok, err := s.userRoles.HasRole(ctx, userID, domain.AdminRoleName)
	if err != nil {
		return false, eris.Wrap(err, "auth: check admin role")
	}
	return ok, nil
}
