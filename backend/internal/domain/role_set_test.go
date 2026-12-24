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
