package domain

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTextRule_Parse_PanicsWithoutTooLong(t *testing.T) {
	t.Parallel()
	require.Panics(t, func() {
		_, _ = (textRule{max: 1}).parse("a")
	})
}

func TestTextRule_Parse_OptionalAllowsEmpty(t *testing.T) {
	t.Parallel()
	rule := textRule{max: BioMax, tooLong: ErrBioTooLong}
	got, err := rule.parse(" \t\n ")
	require.NoError(t, err)
	require.Equal(t, "", got)
}
