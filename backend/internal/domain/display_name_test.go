package domain

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseDisplayName(t *testing.T) {
	t.Parallel()
	name, err := ParseDisplayName("Adminah")
	require.NoError(t, err)
	require.Equal(t, DisplayName("Adminah"), name)
}
