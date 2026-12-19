package domain

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestRoleShape(t *testing.T) {
	t.Parallel()

	roleType := reflect.TypeFor[Role]()
	want := map[string]reflect.Type{
		"ID":   reflect.TypeFor[string](),
		"Name": reflect.TypeFor[RoleName](),
	}

	for name, typ := range want {
		field, ok := roleType.FieldByName(name)
		if !ok {
			t.Fatalf("Role missing field %s", name)
		}
		if field.Type != typ {
			t.Fatalf("Role.%s type = %v, want %v", name, field.Type, typ)
		}
		if len(field.Tag) != 0 {
			t.Fatalf("Role.%s should not have struct tags, got %q", name, field.Tag)
		}
	}
}

func TestRoleIsSystem(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		role Role
		want bool
	}{
		{name: "admin", role: Role{Name: AdminRoleName}, want: true},
		{name: "general", role: Role{Name: GeneralRoleName}, want: true},
		{name: "empty", role: Role{Name: ""}, want: false},
		{name: "unknown", role: Role{Name: "unknown"}, want: false},
		{name: "case-sensitive Admin", role: Role{Name: "Admin"}, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, tc.role.IsSystem())
		})
	}
}

func TestIsLastAdmin(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		adminCount int64
		want       bool
	}{
		{name: "single admin", adminCount: 1, want: true},
		{name: "two admins", adminCount: 2, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, IsLastAdmin(tc.adminCount))
		})
	}
}

func TestNewRole(t *testing.T) {
	t.Parallel()
	first, err := NewRole("editor")
	require.NoError(t, err)
	second, err := NewRole("editor")
	require.NoError(t, err)
	require.NotEmpty(t, first.ID)
	require.NotEmpty(t, second.ID)
	require.NotEqual(t, first.ID, second.ID)
	require.Equal(t, RoleName("editor"), first.Name)
}

func TestRole_Rename(t *testing.T) {
	t.Parallel()
	role := Role{Name: "editor"}
	require.NoError(t, role.Rename("reviewer"))
	require.Equal(t, RoleName("reviewer"), role.Name)
	for _, name := range []RoleName{AdminRoleName, GeneralRoleName} {
		role := Role{Name: name}
		require.ErrorIs(t, role.Rename("reviewer"), ErrSystemRoleImmutable)
		require.Equal(t, name, role.Name)
	}
}

func TestRole_EnsureMutable(t *testing.T) {
	t.Parallel()
	require.ErrorIs(t, Role{Name: AdminRoleName}.EnsureMutable(), ErrSystemRoleImmutable)
	require.ErrorIs(t, Role{Name: GeneralRoleName}.EnsureMutable(), ErrSystemRoleImmutable)
	require.NoError(t, Role{Name: "editor"}.EnsureMutable())
}

func TestRole_RenameAndDeleteProperties(t *testing.T) {
	t.Parallel()
	names := rapid.OneOf(
		rapid.SampledFrom([]string{string(AdminRoleName), string(GeneralRoleName)}),
		rapid.StringMatching(fmt.Sprintf("^[a-z0-9_-]{1,%d}$", RoleNameMax)),
	)
	rapid.Check(t, func(t *rapid.T) {
		a := RoleName(names.Draw(t, "current"))
		b := RoleName(names.Draw(t, "requested"))
		role := Role{Name: a}
		system := role.IsSystem()
		guardErr := role.EnsureMutable()
		err := role.Rename(b)
		if system {
			require.ErrorIs(t, guardErr, ErrSystemRoleImmutable)
			require.ErrorIs(t, err, guardErr)
			require.Equal(t, a, role.Name)
		} else {
			require.NoError(t, guardErr)
			require.NoError(t, err)
			require.Equal(t, b, role.Name)
		}
	})
}
