package domain

// RoleSet is a collection of roles assigned to a user. It exists to express
// User/Role invariants (e.g. "this set retains the admin role") as domain
// behaviour rather than usecase-layer plumbing.
//
// "Set" denotes intent — a role collection queried for membership — not an
// enforced-unique invariant: the type is a plain slice and does not de-dupe.
// Callers de-dupe role ids upstream; ContainsAdmin does not rely on uniqueness.
type RoleSet []Role

// NewRoleSet copies non-nil roles in argument order, preserving duplicates.
// It returns nil when there are no non-nil roles.
func NewRoleSet(roles ...*Role) RoleSet {
	var set RoleSet
	for _, role := range roles {
		if role != nil {
			set = append(set, *role)
		}
	}
	return set
}

// ContainsAdmin reports whether the set includes the built-in admin role.
// It underpins the self-demotion guard: a self-editing admin's final role set
// must satisfy ContainsAdmin to keep its admin membership.
func (rs RoleSet) ContainsAdmin() bool {
	for _, r := range rs {
		if r.Name == AdminRoleName {
			return true
		}
	}
	return false
}

// CanViewPrivilegedUserField reports whether the caller is the target user or
// holds the admin role. A nil callerRoles means the caller has no roles, so
// only the self check applies.
func CanViewPrivilegedUserField(caller, target UserID, callerRoles RoleSet) bool {
	return caller != "" && (caller == target || callerRoles.ContainsAdmin())
}
