package domain

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFSRSState_IsStruggling(t *testing.T) {
	t.Parallel()
	for _, stability := range []float64{1, 7, 30} {
		for _, tc := range []struct {
			lapses int
			want   bool
		}{{0, false}, {1, true}, {5, true}} {
			s := FSRSState{Lapses: tc.lapses, Stability: stability}
			require.Equal(t, tc.want, s.IsStruggling(), "lapses %d, stability %g", tc.lapses, stability)
		}
	}
}
