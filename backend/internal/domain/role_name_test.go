package domain

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseRoleName(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		input string
		want  error
	}{
		{strings.Repeat("a", 51), ErrRoleNameTooLong},
		{"Admin Smith", ErrRoleNameInvalid},
		{"", ErrRoleNameRequired},
		{"   ", ErrRoleNameRequired},
	} {
		_, err := ParseRoleName(tc.input)
		require.ErrorIs(t, err, tc.want, "input %q", tc.input)
	}
}
