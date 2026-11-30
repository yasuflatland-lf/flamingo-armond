package domain

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewRoleSet_SkipsNilAndKeepsOrder(t *testing.T) {
	t.Parallel()

	admin := Role{ID: "r-admin", Name: AdminRoleName}
	general := Role{ID: "r-general", Name: GeneralRoleName}
	want := RoleSet{general, admin, general}

	got := NewRoleSet(nil, &general, nil, &admin, &general)
	general.Name = AdminRoleName

	require.Equal(t, want, got)
	require.Nil(t, NewRoleSet())
	require.Nil(t, NewRoleSet(nil, nil))
}

func TestCanViewPrivilegedUserField(t *testing.T) {
	t.Parallel()

	adminRoles := RoleSet{{Name: AdminRoleName}}
	generalRoles := RoleSet{{Name: GeneralRoleName}}
	tests := []struct {
		name        string
		caller      UserID
		target      UserID
		callerRoles RoleSet
		want        bool
	}{
		{name: "self without roles", caller: "u-self", target: "u-self", want: true},
		{name: "admin viewing another user", caller: "u-admin", target: "u-target", callerRoles: adminRoles, want: true},
		{name: "non-admin viewing another user", caller: "u-general", target: "u-target", callerRoles: generalRoles},
		{name: "empty caller with admin role", target: "u-target", callerRoles: adminRoles},
		{name: "no roles viewing another user", caller: "u-caller", target: "u-target"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tt.want, CanViewPrivilegedUserField(tt.caller, tt.target, tt.callerRoles))
		})
	}
}

func TestRoleSet_ContainsAdmin(t *testing.T) {
	t.Parallel()

	admin := Role{ID: "r-admin", Name: AdminRoleName}
	general := Role{ID: "r-general", Name: GeneralRoleName}

	require.True(t, RoleSet{admin}.ContainsAdmin(), "single admin role")
	require.True(t, RoleSet{general, admin}.ContainsAdmin(), "admin among others")
	require.False(t, RoleSet{general}.ContainsAdmin(), "no admin role")
	require.False(t, RoleSet{}.ContainsAdmin(), "empty set has no admin")
	require.False(t, RoleSet(nil).ContainsAdmin(), "nil set has no admin")
}
