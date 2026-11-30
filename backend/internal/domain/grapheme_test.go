package domain

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

const kssa = "\u0915\u094D\u0937"

func TestGraphemeCount_Pins(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		input string
		want  int
	}{
		{"empty", "", 0},
		{"ASCII", "abc", 3},
		{"Indic conjunct", kssa, 1},
		{"ZWJ family emoji", "\U0001F468\u200D\U0001F469\u200D\U0001F467\u200D\U0001F466", 1},
		{"combining accent", "e\u0301", 1},
		{"CRLF", "a\r\nb", 3},
		{"invalid UTF-8", "\xff\xfe", 2},
		{"ANSI escape", "\x1b[31m", 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, GraphemeCount(tt.input))
		})
	}
}

func TestGraphemeCount_Property_AdditiveOverASCII(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		s := rapid.StringMatching("[ -~]*").Draw(t, "printable ASCII")
		require.Equal(t, len(s), GraphemeCount(s))
	})
}

func TestParseCardText_IndicConjunctAtLimit(t *testing.T) {
	t.Parallel()
	_, err := ParseCardText(strings.Repeat(kssa, CardTextMax), ErrCardFrontRequired, ErrCardFrontTooLong)
	require.NoError(t, err)
	_, err = ParseCardText(strings.Repeat(kssa, CardTextMax+1), ErrCardFrontRequired, ErrCardFrontTooLong)
	require.ErrorIs(t, err, ErrCardFrontTooLong)
}

func TestParseCardgroupName_IndicConjunctAtLimit(t *testing.T) {
	t.Parallel()
	_, err := ParseCardgroupName(strings.Repeat(kssa, CardgroupNameMax))
	require.NoError(t, err)
	_, err = ParseCardgroupName(strings.Repeat(kssa, CardgroupNameMax+1))
	require.ErrorIs(t, err, ErrCardgroupNameTooLong)
}

func TestParseDisplayName_IndicConjunctAtLimit(t *testing.T) {
	t.Parallel()
	_, err := ParseDisplayName(strings.Repeat(kssa, DisplayNameMax))
	require.NoError(t, err)
	_, err = ParseDisplayName(strings.Repeat(kssa, DisplayNameMax+1))
	require.ErrorIs(t, err, ErrDisplayNameTooLong)
}

func TestParseBio_IndicConjunctAtLimit(t *testing.T) {
	t.Parallel()
	atLimit := strings.Repeat(kssa, BioMax)
	overLimit := strings.Repeat(kssa, BioMax+1)
	_, err := ParseBio(&atLimit)
	require.NoError(t, err)
	_, err = ParseBio(&overLimit)
	require.ErrorIs(t, err, ErrBioTooLong)
}

func TestParseDescription_IndicConjunctAtLimit(t *testing.T) {
	t.Parallel()
	atLimit := strings.Repeat(kssa, DescriptionMax)
	overLimit := strings.Repeat(kssa, DescriptionMax+1)
	_, err := ParseDescription(&atLimit)
	require.NoError(t, err)
	_, err = ParseDescription(&overLimit)
	require.ErrorIs(t, err, ErrDescriptionTooLong)
}
