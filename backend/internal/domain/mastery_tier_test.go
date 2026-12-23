package domain

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMasteryStabilityDays_DefaultBoundaries(t *testing.T) {
	t.Parallel()
	require.Equal(t, 7.0, LearnedStabilityDays)
	require.Equal(t, 21.0, MatureStabilityDays)

	require.Equal(t, [...]float64{7, 21}, MasteryTierBounds)
	require.Less(t, MasteryTierBounds[0], MasteryTierBounds[1])
}

func TestIsLearned(t *testing.T) {
	t.Parallel()
	require.False(t, IsLearned(math.Nextafter(7, 0)))
	require.True(t, IsLearned(7))
	require.True(t, IsLearned(21))
	require.False(t, IsLearned(math.NaN()))
}
