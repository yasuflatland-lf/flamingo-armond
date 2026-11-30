package domain

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func genGoSpacePad() *rapid.Generator[string] {
	space := rapid.SampledFrom([]string{" ", "\t", "\n", "\v", "\f", "\r", "\u0085", "\u00a0", "\u3000"})
	return rapid.Map(rapid.SliceOfN(space, 0, 3), func(parts []string) string {
		return strings.Join(parts, "")
	})
}

// TestParseRoleName_Property_CanonicalFixedPoint checks that accepted names are bounded canonical slugs that parse to themselves and rejections carry a role-name sentinel.
func TestParseRoleName_Property_CanonicalFixedPoint(t *testing.T) {
	t.Parallel()
	atoms := rapid.SampledFrom([]string{"a", "Z", "0", "_", "-", " ", "\u3000", "!", "\u0130", "\u212a", "\u00e9"})
	rapid.Check(t, func(t *rapid.T) {
		input := strings.Join(rapid.SliceOfN(atoms, 0, 60).Draw(t, "atoms"), "")
		name, err := ParseRoleName(input)
		if err != nil {
			require.True(t, errors.Is(err, ErrRoleNameRequired) || errors.Is(err, ErrRoleNameTooLong) || errors.Is(err, ErrRoleNameInvalid), "unexpected error: %v", err)
			return
		}
		require.Equal(t, strings.ToLower(strings.TrimSpace(input)), string(name))
		require.Regexp(t, "^[a-z0-9_-]+$", string(name))
		require.LessOrEqual(t, len(name), RoleNameMax)
		again, err := ParseRoleName(string(name))
		require.NoError(t, err)
		require.Equal(t, name, again)
	})
}

// TestParseRoleName_Property_AcceptsAnyCasedSlug checks that padded mixed-case slugs parse to lowercase.
func TestParseRoleName_Property_AcceptsAnyCasedSlug(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		slug := rapid.StringMatching("[a-zA-Z0-9_-]{1,50}").Draw(t, "slug")
		name, err := ParseRoleName(genGoSpacePad().Draw(t, "left") + slug + genGoSpacePad().Draw(t, "right"))
		require.NoError(t, err)
		require.Equal(t, strings.ToLower(slug), string(name))
	})
}

// TestParseDisplayName_Property_ReservedAnyCaseAndPadding checks that reserved names match in any case with padding and require a whole-name match.
func TestParseDisplayName_Property_ReservedAnyCaseAndPadding(t *testing.T) {
	t.Parallel()
	names := slices.Sorted(maps.Keys(reservedDisplayNames))
	rapid.Check(t, func(t *rapid.T) {
		name := rapid.SampledFrom(names).Draw(t, "reserved")
		cased := strings.Map(func(r rune) rune {
			if r == 'i' && rapid.IntRange(0, 3).Draw(t, "dotted") == 0 {
				return '\u0130'
			}
			if rapid.Bool().Draw(t, "upper") {
				return unicode.ToUpper(r)
			}
			return r
		}, name)
		left, right := genGoSpacePad().Draw(t, "left"), genGoSpacePad().Draw(t, "right")
		_, err := ParseDisplayName(left + cased + right)
		require.ErrorIs(t, err, ErrDisplayNameReserved)
		extended := cased + rapid.StringMatching("[a-z]").Draw(t, "suffix")
		if _, reserved := reservedDisplayNames[strings.ToLower(extended)]; !reserved {
			_, err := ParseDisplayName(left + extended + right)
			require.NotErrorIs(t, err, ErrDisplayNameReserved)
		}
	})
}

// TestParseCEFRLevel_Property_CanonicalTokens checks that padded tokens parse case-insensitively to their levels and unrecognized tokens yield unknown.
func TestParseCEFRLevel_Property_CanonicalTokens(t *testing.T) {
	t.Parallel()
	tokens := []string{"A1", "A2", "B1", "B2", "C1", "C2"}
	rapid.Check(t, func(t *rapid.T) {
		index := rapid.IntRange(0, len(tokens)-1).Draw(t, "index")
		token := tokens[index]
		if rapid.Bool().Draw(t, "lower") {
			token = strings.ToLower(token)
		}
		level, ok := ParseCEFRLevel(genGoSpacePad().Draw(t, "left") + token + genGoSpacePad().Draw(t, "right"))
		require.True(t, ok)
		require.Equal(t, CEFRLevel(index+1), level)

		input := rapid.StringMatching("[A-Za-z0-9]{0,3}").Draw(t, "input")
		if !slices.Contains(tokens, strings.ToUpper(strings.TrimSpace(input))) {
			level, ok := ParseCEFRLevel(input)
			require.False(t, ok)
			require.Equal(t, CEFRUnknown, level)
		}
	})
}

// TestCEFRLevel_Property_HarderIsMax checks that Harder is the commutative, associative, idempotent maximum of two levels.
func TestCEFRLevel_Property_HarderIsMax(t *testing.T) {
	t.Parallel()
	levels := rapid.IntRange(int(CEFRUnknown), int(CEFRC2))
	rapid.Check(t, func(t *rapid.T) {
		a, b, c := CEFRLevel(levels.Draw(t, "a")), CEFRLevel(levels.Draw(t, "b")), CEFRLevel(levels.Draw(t, "c"))
		require.Equal(t, max(a, b), a.Harder(b))
		require.Equal(t, a.Harder(b), b.Harder(a))
		require.Equal(t, a.Harder(b).Harder(c), a.Harder(b.Harder(c)))
		require.Equal(t, a, a.Harder(a))
	})
}

// TestNormalizeWord_Property_IdempotentCanonicalSpacing checks that normalized words are fixed points with trimmed edges and no doubled spaces.
func TestNormalizeWord_Property_IdempotentCanonicalSpacing(t *testing.T) {
	t.Parallel()
	atoms := rapid.SampledFrom([]string{
		"a", "B", "I", "\u0130", "\u0307", "\u0308", "\u0301", "\u212b", "\u212a", "\u2126",
		" ", "\u00a0", "\u3000", "\t", "'", "\u2018", "\u2019", ".", "!", "$", "\u00df", "\u03a3", "\u03c2", "\ufb01", "-",
	})
	rapid.Check(t, func(t *rapid.T) {
		input := strings.Join(rapid.SliceOfN(atoms, 0, 10).Draw(t, "atoms"), "")
		word := NormalizeWord(input)
		require.Equal(t, word, NormalizeWord(word))
		require.Equal(t, strings.TrimSpace(word), word)
		require.NotContains(t, word, "  ")
	})
}
