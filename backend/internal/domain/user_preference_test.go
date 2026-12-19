package domain

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUserPreference_EffectiveSettings(t *testing.T) {
	t.Parallel()
	ratio, err := ParseNewCardRatio(3, 4)
	require.NoError(t, err)
	for _, tc := range []struct {
		name      string
		pref      *UserPreference
		wantRatio NewCardRatio
		wantMode  LearnDisplayMode
	}{
		{"nil", nil, DefaultNewCardRatio, DefaultLearnDisplayMode},
		{"unset", &UserPreference{}, DefaultNewCardRatio, DefaultLearnDisplayMode},
		{"set", &UserPreference{NewCardRatio: ratio, LearnDisplayMode: LearnDisplayAlwaysVisible}, ratio, LearnDisplayAlwaysVisible},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.wantRatio, tc.pref.EffectiveNewCardRatio())
			require.Equal(t, tc.wantMode, tc.pref.EffectiveLearnDisplayMode())
		})
	}
}
