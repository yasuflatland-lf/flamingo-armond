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

var lineAtoms = []string{
	"cat", "Dog", "a(b", " ", "\t", "\u3000", "\u732b", "\u3044\u306c", "\u30ab", "(x)", "[v]",
	"(", "[", ")", "-", ";", "1", "\u00e9", "!", "@", "\U0001F600", "\uff71", "\xff",
	"\uff11", "\u3007", "\u3021", "\u3038",
}

func genLine() *rapid.Generator[string] {
	return rapid.Map(rapid.SliceOfN(rapid.SampledFrom(lineAtoms), 0, 6), func(a []string) string { return strings.Join(a, "") })
}

// Whitespace followed by '(' or '[' would start a definition.
func genFront() *rapid.Generator[string] {
	first := rapid.StringMatching("[A-Za-z]")
	tokens := rapid.SampledFrom([]string{"a", "Z", "0", "-", ";", ":", "\\", "(s)", " b"})
	tail := rapid.SliceOfN(tokens, 0, 8)
	return rapid.Custom(func(t *rapid.T) string {
		return first.Draw(t, "first") + strings.Join(tail.Draw(t, "tail"), "")
	})
}

// Include U+3007 and fullwidth digits to guard against lexer stalls.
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

// HARD diagnostics can be document-wide, such as the empty-payload diagnostic for whitespace-only input.
// Process appends lexer and grammar diagnostics separately, so only per-line ordering is guaranteed.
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

func TestProcess_Property_LineLocality(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		lines := rapid.SliceOfN(genLine(), 1, 6).Draw(t, "lines")
		eol := rapid.SampledFrom([]string{"\n", "\r\n", "\r"}).Draw(t, "eol")
		doc := strings.Join(lines, eol)
		if strings.TrimSpace(doc) == "" {
			return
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

func TestProcess_Property_OneLineOneOutcome(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		lines := rapid.SliceOfN(genLine(), 1, 8).Draw(t, "lines")
		eol := rapid.SampledFrom([]string{"\n", "\r\n", "\r"}).Draw(t, "eol")
		doc := strings.Join(lines, eol)
		if strings.TrimSpace(doc) == "" {
			return
		}
		words, diagnostics, err := textdic.Process(doc)
		require.NoError(t, err)
		want, got := map[int]int{}, map[int]int{}
		for i, line := range lines {
			if strings.TrimSpace(line) != "" {
				want[i+1] = 1
			}
		}
		for _, w := range words {
			got[w.Line]++
		}
		for _, d := range diagnostics {
			got[d.Line]++
		}
		require.Equal(t, want, got)
	})
}
