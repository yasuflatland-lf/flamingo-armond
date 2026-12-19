package textdic_test

import (
	"cmp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"backend/internal/textdic"
)

// lineAtoms are single-line fragments: ASCII headwords, the whitespace the
// lexer skips (including U+3000), Japanese definition openers, brackets, an
// unrecognized character and invalid UTF-8.
var lineAtoms = []string{
	"cat", "Dog", "a(b", " ", "\t", "\u3000", "\u732b", "\u3044\u306c", "\u30ab", "(x)", "[v]",
	"(", "[", ")", "-", ";", "1", "\u00e9", "!", "@", "\U0001F600", "\uff71", "\xff",
	"\uff11", "\u3007", "\u3021", "\u3038",
}

func genLine() *rapid.Generator[string] {
	return rapid.Map(rapid.SliceOfN(rapid.SampledFrom(lineAtoms), 0, 6), func(a []string) string { return strings.Join(a, "") })
}

// genFront draws an ASCII headword starting with a letter. Its tokens exercise
// front-word runes including digits, '-', ';', ':', '\', and "(s)" as in "take(s)".
// Spaces occur only in " b", so each precedes a letter. The front cannot end in
// whitespace or contain whitespace followed by '(' or '[', which would start a definition.
func genFront() *rapid.Generator[string] {
	first := rapid.StringMatching("[A-Za-z]")
	tokens := rapid.SampledFrom([]string{"a", "Z", "0", "-", ";", ":", "\\", "(s)", " b"})
	tail := rapid.SliceOfN(tokens, 0, 8)
	return rapid.Custom(func(t *rapid.T) string {
		return first.Draw(t, "first") + strings.Join(tail.Draw(t, "tail"), "")
	})
}

// genBack draws a back starting with Han, Hiragana, Katakana, '(', '[', U+3007,
// or a fullwidth digit. Anything can follow up to the end of the line. Trailing
// spaces are trimmed because the lexer trims them. U+3007 and fullwidth digits
// used to stall the lexer. It now classifies them as Japanese definition openers,
// so the generator pins them as ordinary backs.
func genBack() *rapid.Generator[string] {
	first := rapid.SampledFrom([]string{"\u732b", "\u3044", "\u30ab", "(", "[", "\u3007", "\uff11", "\uff10"})
	tokens := rapid.SampledFrom([]string{
		"\u732b", "\u3044\u306c", "a", " ", "(x)", "[v]", "!", "1", "\u3001", ";", "\U0001F600", "\u3007", "\uff11",
	})
	tail := rapid.SliceOfN(tokens, 0, 6)
	return rapid.Custom(func(t *rapid.T) string {
		return strings.TrimRight(first.Draw(t, "first")+strings.Join(tail.Draw(t, "tail"), ""), " ")
	})
}

// TestProcess_Property_SerializeParseRoundTrip: serialize 1-6 (front, back) pairs
// as front + separator (space, tab, double space, or U+3000) + back + LF, CRLF, or CR.
// The final terminator is optional. Process returns exactly the pairs in order
// with Line == index+1, no error, and no diagnostics.
func TestProcess_Property_SerializeParseRoundTrip(t *testing.T) {
	t.Parallel()
	front, back := genFront(), genBack()
	sep := rapid.SampledFrom([]string{" ", "\t", "  ", "\u3000"})
	eol := rapid.SampledFrom([]string{"\n", "\r\n", "\r"})
	rapid.Check(t, func(t *rapid.T) {
		n := rapid.IntRange(1, 6).Draw(t, "entries")
		want := make([]textdic.ParsedWord, n)
		var doc strings.Builder
		for i := range want {
			word := textdic.ParsedWord{Front: front.Draw(t, "front"), Back: back.Draw(t, "back"), Line: i + 1}
			want[i] = word
			doc.WriteString(word.Front)
			doc.WriteString(sep.Draw(t, "separator"))
			doc.WriteString(word.Back)
			if i < n-1 || rapid.Bool().Draw(t, "terminated") {
				doc.WriteString(eol.Draw(t, "eol"))
			}
		}

		words, errs, err := textdic.Process(doc.String())
		require.NoError(t, err)
		require.Empty(t, errs)
		require.Equal(t, want, words)
	})
}

// TestProcess_Property_LinesInRange: for a document of n lines joined by any mix
// of "\n", "\r\n", and "\r" (optionally terminated), Process never returns a fatal
// error, every word and every diagnostic points at a line in [1, n], every
// word has a non-empty trimmed front and back, and no diagnostic has the
// Unknown kind.
func TestProcess_Property_LinesInRange(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		lines := rapid.SliceOfN(genLine(), 1, 8).Draw(t, "lines")
		var b strings.Builder
		for i, l := range lines {
			b.WriteString(l)
			if i < len(lines)-1 || rapid.Bool().Draw(t, "terminated") {
				b.WriteString(rapid.SampledFrom([]string{"\n", "\r\n", "\r"}).Draw(t, "eol"))
			}
		}
		doc := b.String()
		words, errs, err := textdic.Process(doc)
		require.NoError(t, err)
		for _, w := range words {
			require.True(t, w.Line >= 1 && w.Line <= len(lines), "word %+v outside [1,%d] in %q", w, len(lines), doc)
			require.NotEmpty(t, w.Front)
			require.NotEmpty(t, w.Back)
			require.Equal(t, strings.TrimSpace(w.Front), w.Front)
			require.Equal(t, strings.TrimSpace(w.Back), w.Back)
		}
		for _, e := range errs {
			require.NotEqual(t, textdic.SkipKindUnknown, e.Kind)
			if len(doc) > 0 {
				require.True(t, e.Line >= 1 && e.Line <= len(lines), "error %+v outside [1,%d] in %q", e, len(lines), doc)
			}
		}
	})
}

// skips drops HARD diagnostics and orders the rest by line. HARD errors are
// not line-local: a whitespace-only payload yields an empty-payload diagnostic
// that the same line inside a larger document does not. Process appends lexer
// and grammar diagnostics to separate lists, so
// only the per-line order is a contract.
func skips(es []textdic.ValidationError) []textdic.ValidationError {
	out := []textdic.ValidationError{}
	for _, e := range es {
		if e.Kind != textdic.SkipKindHard {
			out = append(out, e)
		}
	}
	slices.SortStableFunc(out, func(a, b textdic.ValidationError) int { return cmp.Compare(a.Line, b.Line) })
	return out
}

// TestProcess_Property_LineLocality: parsing a document equals parsing each
// line on its own with Line shifted to the line's position, for words and for
// skip diagnostics, whichever terminator separates the lines.
func TestProcess_Property_LineLocality(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		lines := rapid.SliceOfN(genLine(), 1, 6).Draw(t, "lines")
		eol := rapid.SampledFrom([]string{"\n", "\r\n", "\r"}).Draw(t, "eol")
		doc := strings.Join(lines, eol)
		if strings.TrimSpace(doc) == "" {
			return // the empty payload has its own pinned diagnostic
		}
		words, errs, err := textdic.Process(doc)
		require.NoError(t, err)

		wantWords := []textdic.ParsedWord{}
		wantErrs := []textdic.ValidationError{}
		for i, l := range lines {
			if l == "" {
				continue
			}
			ws, es, err := textdic.Process(l)
			require.NoError(t, err)
			for _, w := range ws {
				w.Line = i + 1
				wantWords = append(wantWords, w)
			}
			for _, e := range skips(es) {
				e.Line = i + 1
				wantErrs = append(wantErrs, e)
			}
		}
		require.Equal(t, wantWords, words)
		require.Equal(t, wantErrs, skips(errs))
	})
}

// FuzzProcess: arbitrary bytes never produce a fatal error, an Unknown-kind
// diagnostic, or a syntax error, and every word carries both sides.
func FuzzProcess(f *testing.F) {
	for _, s := range []string{"", "apple \u308a\u3093\u3054", "a \u732b\r\n\r\nb \u72ac", "a \u732b\rb \u72ac", "@x\ry \u72ac", "@broken\n", "orphan", "\r\n[", "\xff\xfe", "one \uff11\u3064\n", "\u3007"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		words, errs, err := textdic.Process(s)
		require.NoError(t, err)
		for _, w := range words {
			require.NotEmpty(t, w.Front)
			require.NotEmpty(t, w.Back)
		}
		for _, e := range errs {
			require.NotEqual(t, textdic.SkipKindUnknown, e.Kind)
			require.False(t, strings.HasPrefix(e.Message, "syntax error"), "unexpected syntax error: %+v", e)
		}
	})
}
