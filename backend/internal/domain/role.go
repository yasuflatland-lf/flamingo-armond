package domain

import (
	"errors"

	"github.com/rotisserie/eris"
)

// ErrSystemRoleImmutable is returned when a system role would be renamed or deleted.
var ErrSystemRoleImmutable = errors.New("role: system roles cannot be renamed or deleted")

// Role is an application role. User-role membership stays outside the domain
// model and is queried through the repository layer.
type Role struct {
	ID   string
	Name RoleName
}

// NewRole assigns an ID to a role with a name obtained from ParseRoleName.
func NewRole(name RoleName) (*Role, error) {
	id, err := NewID()
	if err != nil {
		return nil, eris.Wrap(err, "role: new id")
	}
	return &Role{ID: id, Name: name}, nil
}

// Rename changes the name of a non-system role.
func (r *Role) Rename(name RoleName) error {
	if err := r.EnsureMutable(); err != nil {
		return err
	}
	r.Name = name
	return nil
}

// EnsureMutable returns ErrSystemRoleImmutable when r is a built-in system
// role. Renaming and deleting share this rule.
func (r Role) EnsureMutable() error {
	if r.IsSystem() {
		return ErrSystemRoleImmutable
	}
	return nil
}

// AdminRoleName and GeneralRoleName are the two built-in system role names.
const (
	AdminRoleName   RoleName = "admin"
	GeneralRoleName RoleName = "general"
)

// systemRoleNames is the set of role names that are owned by the system.
var systemRoleNames = map[RoleName]struct{}{
	AdminRoleName:   {},
	GeneralRoleName: {},
}

// IsSystem reports whether r is one of the built-in system roles.
func (r Role) IsSystem() bool {
	_, ok := systemRoleNames[r.Name]
	return ok
}

// IsLastAdmin reports whether adminCount represents the final admin in the
// system. Deleting that account would leave the system with no admin, so callers
// refuse the deletion. The threshold lives in the domain because it is an
// availability invariant, not application plumbing.
func IsLastAdmin(adminCount int64) bool {
	return adminCount <= 1
}
