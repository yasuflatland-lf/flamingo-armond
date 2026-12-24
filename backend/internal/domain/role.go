package domain

import (
	"errors"

	"github.com/rotisserie/eris"
)

var ErrSystemRoleImmutable = errors.New("role: system roles cannot be renamed or deleted")

type Role struct {
	ID   RoleID
	Name RoleName
}

func NewRole(name RoleName) (*Role, error) {
	id, err := NewID()
	if err != nil {
		return nil, eris.Wrap(err, "role: new id")
	}
	return &Role{ID: RoleID(id), Name: name}, nil
}

func (r *Role) Rename(name RoleName) error {
	if err := r.EnsureMutable(); err != nil {
		return err
	}
	r.Name = name
	return nil
}

func (r Role) EnsureMutable() error {
	if r.IsSystem() {
		return ErrSystemRoleImmutable
	}
	return nil
}

const (
	AdminRoleName   RoleName = "admin"
	GeneralRoleName RoleName = "general"
)

var systemRoleNames = map[RoleName]struct{}{
	AdminRoleName:   {},
	GeneralRoleName: {},
}

func (r Role) IsSystem() bool {
	_, ok := systemRoleNames[r.Name]
	return ok
}

func IsLastAdmin(adminCount int64) bool {
	return adminCount <= 1
}
