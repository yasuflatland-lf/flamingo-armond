package domain

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseNewCardRatio_RegressionPins(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		num, den int
		wantErr  error
	}{
		{"73/100 served zero new cards in a 20-card session", 73, 100, ErrNewCardRatioDenominatorTooLarge},
		{"33/100 the off-grid example the frontend documented", 33, 100, ErrNewCardRatioDenominatorTooLarge},
		{"5/17 the enumerated counterexample", 5, 17, ErrNewCardRatioDenominatorNotRepresentable},
		{"3/7 was accepted before the divisibility rule", 3, 7, ErrNewCardRatioDenominatorNotRepresentable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := ParseNewCardRatio(tc.num, tc.den)
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func TestParseNewCardRatio_AcceptsEveryFrontendSelectableShare(t *testing.T) {
	t.Parallel()

	gcd := func(a, b int) int {
		for b != 0 {
			a, b = b, a%b
		}
		return a
	}

	count := 0
	for p := 5; p <= 80; p += 5 {
		count++
		r, err := ParseNewCardRatio(p, 100)
		require.NoError(t, err, "percent=%d", p)
		n, d := r.Numerator(), r.Denominator()
		require.Equal(t, p*d, n*100, "percent=%d", p)
		require.Equal(t, 1, gcd(n, d), "percent=%d", p)
		require.Zero(t, 20%d, "percent=%d", p)
	}
	require.Equal(t, 16, count)
}

func TestParseNewCardRatio_Property_AcceptedPercentsAreTheFivePointGrid(t *testing.T) {
	t.Parallel()
	for p := 1; p < 100; p++ {
		_, err := ParseNewCardRatio(p, 100)
		want := p >= 5 && p <= 80 && p%5 == 0
		require.Equal(t, want, err == nil, "percent=%d, err=%v", p, err)
	}
}

func TestLearnSettingDefaults_MatchFrontend(t *testing.T) {
	t.Parallel()

	require.Equal(t, "flip_to_reveal", DefaultLearnDisplayMode.String())
	require.Equal(t, 1, DefaultNewCardRatio.Numerator())
	require.Equal(t, 5, DefaultNewCardRatio.Denominator())
	require.Equal(t, 4, DefaultNewCardRatio.ReviewShare())
	require.False(t, DefaultNewCardRatio.IsZero())
}
