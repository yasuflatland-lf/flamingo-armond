package domain

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func drawResolvedRoles(t *rapid.T, count int, admin bool) RoleSet {
	roles := make(RoleSet, count)
	for i := range roles {
		id := strconv.Itoa(i)
		roles[i] = Role{ID: RoleID(id), Name: RoleName("role-" + id)}
	}
	if admin {
		roles[rapid.IntRange(0, count-1).Draw(t, "adminIndex")].Name = AdminRoleName
	}
	return roles
}

func drawRoleChange(t *rapid.T) (int, RoleSet) {
	requested := rapid.IntRange(0, 20).Draw(t, "requested")
	count := rapid.IntRange(0, requested).Draw(t, "resolved")
	return requested, drawResolvedRoles(t, count, count > 0 && rapid.Bool().Draw(t, "admin"))
}

func roleChangeOracle(self bool, requested int, resolved RoleSet) RoleChangeVerdict {
	if len(resolved) < requested {
		return RoleChangeUnknownRole
	}
	for _, role := range resolved {
		if role.Name == AdminRoleName {
			return RoleChangeAllowed
		}
	}
	if self {
		return RoleChangeRevokesOwnAdmin
	}
	return RoleChangeNeedsLastAdminGuard
}

func TestEvaluateRoleChange_Property_MatchesRuleOrder(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		self := rapid.Bool().Draw(t, "self")
		requested, resolved := drawRoleChange(t)
		want := roleChangeOracle(self, requested, resolved)
		require.Equal(t, want, EvaluateRoleChange(self, requested, resolved))
	})
}

func TestEvaluateRoleChange_Property_UnknownRoleWinsForEveryone(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		requested := rapid.IntRange(1, 20).Draw(t, "requested")
		count := rapid.IntRange(0, requested-1).Draw(t, "resolved")
		resolved := drawResolvedRoles(t, count, count > 0 && rapid.Bool().Draw(t, "admin"))
		for _, self := range []bool{false, true} {
			require.Equal(t, RoleChangeUnknownRole, EvaluateRoleChange(self, requested, resolved))
		}
	})
}

func TestEvaluateRoleChange_Property_NeverUnknownWhenEveryRoleResolved(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		requested := rapid.IntRange(0, 20).Draw(t, "requested")
		resolved := drawResolvedRoles(t, requested, requested > 0 && rapid.Bool().Draw(t, "admin"))
		for _, self := range []bool{false, true} {
			require.NotEqual(t, RoleChangeUnknownRole, EvaluateRoleChange(self, requested, resolved))
		}
	})
}

func TestEvaluateRoleChange_Property_KeepingAdminIsAllowed(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		requested := rapid.IntRange(1, 20).Draw(t, "requested")
		resolved := drawResolvedRoles(t, requested, true)
		for _, self := range []bool{false, true} {
			require.Equal(t, RoleChangeAllowed, EvaluateRoleChange(self, requested, resolved))
		}
	})
}
