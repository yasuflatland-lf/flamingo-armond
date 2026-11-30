package domain

import (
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
		{name: "below limit", current: GeneralUserCardgroupLimit - 1, remaining: 1},
		{name: "at limit", current: GeneralUserCardgroupLimit, reached: true},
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
