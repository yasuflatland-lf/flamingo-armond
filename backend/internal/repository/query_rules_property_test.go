package repository

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestClampPageSize_Property(t *testing.T) {
	t.Parallel()

	require.Equal(t, 0, ClampPageSize(-1))
	require.Equal(t, PageCap, ClampPageSize(PageCap+1))
	rapid.Check(t, func(t *rapid.T) {
		a := rapid.Int().Draw(t, "a")
		b := rapid.Int().Draw(t, "b")
		got := ClampPageSize(a)
		require.GreaterOrEqual(t, got, 0)
		require.LessOrEqual(t, got, PageCap)
		if 0 <= a && a <= PageCap {
			require.Equal(t, a, got)
		}
		if a <= b {
			require.LessOrEqual(t, got, ClampPageSize(b))
		} else {
			require.LessOrEqual(t, ClampPageSize(b), got)
		}
		require.Equal(t, got, ClampPageSize(got))
	})
}

func TestSearchLikePattern_Property(t *testing.T) {
	t.Parallel()

	pattern, ok := searchLikePattern(nil)
	require.Empty(t, pattern)
	require.False(t, ok)

	whitespace := rapid.StringOf(rapid.SampledFrom([]rune{' ', '\t', '\n', '\r', '\u2003'}))
	term := rapid.StringOf(rapid.SampledFrom([]rune{'a', 'b', '%', '_', '\\', ' '}))
	wildcardsAsLetters := strings.NewReplacer("_", "a", "%", "a")
	rapid.Check(t, func(t *rapid.T) {
		blank := whitespace.Draw(t, "blank")
		pattern, ok := searchLikePattern(&blank)
		require.Empty(t, pattern)
		require.False(t, ok)

		search := term.Draw(t, "term")
		trimmed := strings.TrimSpace(search)
		pattern, ok = searchLikePattern(&search)
		require.Equal(t, trimmed != "", ok)

		padded := whitespace.Draw(t, "prefix") + search + whitespace.Draw(t, "suffix")
		paddedPattern, paddedOK := searchLikePattern(&padded)
		require.Equal(t, ok, paddedOK)
		require.Equal(t, pattern, paddedPattern)
		if !ok {
			require.Empty(t, pattern)
			return
		}

		pre := term.Draw(t, "pre")
		post := term.Draw(t, "post")
		for _, hay := range []string{
			term.Draw(t, "hay"),
			pre + trimmed + post,
			pre + wildcardsAsLetters.Replace(trimmed) + post,
		} {
			require.Equal(t, strings.Contains(hay, trimmed), likeMatch(hay, pattern),
				"search %q hay %q", search, hay)
		}
	})
}
