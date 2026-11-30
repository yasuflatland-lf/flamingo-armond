package domain

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

// TestIsLastAdmin_Property_Threshold: the predicate is true at or below one and is downward closed.
func TestIsLastAdmin_Property_Threshold(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		c := rapid.Int64Range(-10, 1000).Draw(t, "count")
		a := rapid.Int64Range(-10, 1000).Draw(t, "a")
		b := rapid.Int64Range(-10, 1000).Draw(t, "b")
		require.Equal(t, c <= 1, IsLastAdmin(c))
		if a <= b && IsLastAdmin(b) {
			require.True(t, IsLastAdmin(a))
		}
	})
}

// TestCardgroupQuota_Property_Threshold: non-exempt quotas reach the limit monotonically; exempt quotas never reach it.
func TestCardgroupQuota_Property_Threshold(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		c := rapid.Int64Range(-10, 1000).Draw(t, "count")
		a := rapid.Int64Range(-10, 1000).Draw(t, "a")
		b := rapid.Int64Range(-10, 1000).Draw(t, "b")
		q := NewCardgroupQuota(c, false)
		require.Equal(t, c >= GeneralUserCardgroupLimit, q.Reached())
		require.Equal(t, max(GeneralUserCardgroupLimit-int(c), 0), q.Remaining())
		require.Equal(t, q.Reached(), q.Remaining() == 0)
		require.Equal(t, int(c), q.Current())
		if a <= b && NewCardgroupQuota(a, false).Reached() {
			require.True(t, NewCardgroupQuota(b, false).Reached())
		}
		exempt := NewCardgroupQuota(c, true)
		require.False(t, exempt.Reached())
		require.Equal(t, math.MaxInt, exempt.Remaining())
	})
}

// TestRoleSet_Property_ContainsAdminIsMembership: membership distributes over concatenation and construction preserves non-nil roles.
func TestRoleSet_Property_ContainsAdminIsMembership(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		roleGen := rapid.Custom(func(t *rapid.T) Role {
			return Role{ID: rapid.StringMatching(`[a-z]{0,3}`).Draw(t, "id"), Name: rapid.SampledFrom([]RoleName{AdminRoleName, GeneralRoleName, "editor"}).Draw(t, "name")}
		})
		roles := rapid.SliceOfN(roleGen, 0, 5)
		a := RoleSet(roles.Draw(t, "a"))
		b := RoleSet(roles.Draw(t, "b"))
		for _, set := range []RoleSet{a, b} {
			found := false
			for _, role := range set {
				found = found || role.Name == AdminRoleName
			}
			require.Equal(t, found, set.ContainsAdmin())
		}
		ab := append(append(RoleSet{}, a...), b...)
		ba := append(append(RoleSet{}, b...), a...)
		require.Equal(t, a.ContainsAdmin() || b.ContainsAdmin(), ab.ContainsAdmin())
		require.Equal(t, ab.ContainsAdmin(), ba.ContainsAdmin())

		values := roles.Draw(t, "pointer roles")
		var pointers []*Role
		var expected RoleSet
		for i := range values {
			if rapid.Bool().Draw(t, "nil") {
				pointers = append(pointers, nil)
			} else {
				pointers = append(pointers, &values[i])
				expected = append(expected, values[i])
			}
		}
		require.Equal(t, expected, NewRoleSet(pointers...))
		ids := rapid.SampledFrom([]UserID{"", "one", "two"})
		caller := ids.Draw(t, "caller")
		target := ids.Draw(t, "target")
		require.Equal(t, caller != "" && (caller == target || a.ContainsAdmin()), CanViewPrivilegedUserField(caller, target, a))
	})
}

// TestRating_Property_ValidRange: valid ratings are 1 through 4, while swipe ratings are 1, 2, or 4.
func TestRating_Property_ValidRange(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		r := rapid.IntRange(-5, 10).Draw(t, "rating")
		require.Equal(t, r >= 1 && r <= 4, Rating(r).IsValid())
		n := rapid.IntRange(-5, 10).Draw(t, "swipe")
		got, err := RatingFromSwipe(n)
		if n == 1 || n == 2 || n == 4 {
			require.NoError(t, err)
			require.True(t, got.IsValid())
			require.Equal(t, got == RatingEasy, got.IsSuccess())
		} else {
			require.Error(t, err)
		}
	})
}
