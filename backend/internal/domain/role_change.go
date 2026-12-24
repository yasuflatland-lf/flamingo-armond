package domain

type RoleChangeVerdict uint8

const (
	RoleChangeAllowed RoleChangeVerdict = iota + 1
	RoleChangeUnknownRole
	RoleChangeRevokesOwnAdmin
	RoleChangeNeedsLastAdminGuard
)

// requested is the number of distinct role ids the caller asked for.
func EvaluateRoleChange(self bool, requested int, resolved RoleSet) RoleChangeVerdict {
	switch {
	case len(resolved) < requested:
		return RoleChangeUnknownRole
	case resolved.ContainsAdmin():
		return RoleChangeAllowed
	case self:
		return RoleChangeRevokesOwnAdmin
	default:
		return RoleChangeNeedsLastAdminGuard
	}
}
