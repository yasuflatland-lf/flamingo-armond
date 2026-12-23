package domain

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFSRSState_IsStruggling(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		lapses    int
		stability float64
		want      bool
	}{
		{0, math.Nextafter(7, 0), false},
		{0, 7, false},
		{0, 30, false},
		{0, math.NaN(), false},
		{1, math.Nextafter(7, 0), true},
		{1, 7, false},
		{1, 30, false},
		{1, math.NaN(), true},
		{5, math.Nextafter(7, 0), true},
		{5, 7, false},
		{5, 30, false},
		{5, math.NaN(), true},
	} {
		s := FSRSState{Lapses: tc.lapses, Stability: tc.stability}
		require.Equal(t, tc.want, s.IsStruggling(), "lapses %d, stability %g", tc.lapses, tc.stability)
	}
}
