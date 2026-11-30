package domain

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCardgroupQuota_ReachedAndRemaining(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		current   int64
		exempt    bool
		reached   bool
		remaining int
	}{
		{name: "empty", remaining: 5},
		{name: "below limit", current: 4, remaining: 1},
		{name: "at limit", current: 5, reached: true},
		{name: "over limit", current: 6, reached: true},
		{name: "exempt below limit", current: 4, exempt: true, remaining: math.MaxInt},
		{name: "exempt at limit", current: 5, exempt: true, remaining: math.MaxInt},
		{name: "exempt over limit", current: 6, exempt: true, remaining: math.MaxInt},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			q := NewCardgroupQuota(tc.current, tc.exempt)
			require.Equal(t, int(tc.current), q.Current())
			require.Equal(t, tc.reached, q.Reached())
			require.Equal(t, tc.remaining, q.Remaining())
		})
	}
}
