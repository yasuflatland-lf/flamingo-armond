package textdic_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"backend/internal/textdic"
)

var unusualLineBreaks = []string{"\v", "\f", "\u0085", "\u2028", "\u2029"}

func TestProcess_UnusualLineBreaksSeparateRows(t *testing.T) {
	t.Parallel()

	for _, sep := range unusualLineBreaks {
		t.Run(fmt.Sprintf("%U", []rune(sep)[0]), func(t *testing.T) {
			t.Parallel()
			words, errs, err := textdic.Process("apple " + defRingo + sep + "banana " + defCat)
			require.NoError(t, err)
			require.Empty(t, errs)
			require.Equal(t, []textdic.ParsedWord{
				{Front: "apple", Back: defRingo, Line: 1},
				{Front: "banana", Back: defCat, Line: 2},
			}, words)
		})
	}
}

func TestProcess_UnusualLineBreakCountsAsOneLine(t *testing.T) {
	t.Parallel()

	words, errs, err := textdic.Process("apple " + defRingo + "\u2028orphan\u2028banana " + defCat)
	require.NoError(t, err)
	require.Equal(t, []textdic.ParsedWord{
		{Front: "apple", Back: defRingo, Line: 1},
		{Front: "banana", Back: defCat, Line: 3},
	}, words)
	require.Len(t, errs, 1)
	require.Equal(t, 2, errs[0].Line)
	require.Equal(t, textdic.SkipKindFrontOnly, errs[0].Kind)
}

func TestProcess_LeadingBOMIsDropped(t *testing.T) {
	t.Parallel()

	words, errs, err := textdic.Process("\ufeffapple " + defRingo + "\n")
	require.NoError(t, err)
	require.Empty(t, errs)
	require.Equal(t, []textdic.ParsedWord{{Front: "apple", Back: defRingo, Line: 1}}, words)
}

func TestProcess_BOMOnlyIsEmptyPayload(t *testing.T) {
	t.Parallel()

	words, errs, err := textdic.Process("\ufeff")
	require.NoError(t, err)
	require.Empty(t, words)
	require.Equal(t, []textdic.ValidationError{
		{Line: 1, Message: "empty payload", Kind: textdic.SkipKindHard},
	}, errs)
}

func TestProcess_BOMAfterFirstCharacterIsKept(t *testing.T) {
	t.Parallel()

	words, errs, err := textdic.Process("apple " + defRingo + "\n\ufeffbanana " + defCat)
	require.NoError(t, err)
	require.Equal(t, []textdic.ParsedWord{{Front: "apple", Back: defRingo, Line: 1}}, words)
	require.Len(t, errs, 1)
	require.Equal(t, 2, errs[0].Line)
	require.Equal(t, textdic.SkipKindUnrecognized, errs[0].Kind)
}

func TestProcess_Property_UnusualBreaksBehaveLikeLF(t *testing.T) {
	t.Parallel()

	atoms := rapid.SampledFrom([]string{"apple", "banana", defRingo, defCat, " ", "\t", "(", ")", "[", "]"})
	line := rapid.Map(rapid.SliceOfN(atoms, 0, 6), func(parts []string) string {
		return strings.Join(parts, "")
	})
	rapid.Check(t, func(t *rapid.T) {
		lines := rapid.SliceOfN(line, 2, 8).Draw(t, "lines")
		sep := rapid.SampledFrom(unusualLineBreaks).Draw(t, "separator")
		wantWords, wantErrs, err := textdic.Process(strings.Join(lines, "\n"))
		require.NoError(t, err)
		words, errs, err := textdic.Process(strings.Join(lines, sep))
		require.NoError(t, err)
		require.Equal(t, wantWords, words)
		require.Equal(t, wantErrs, errs)
	})
}
