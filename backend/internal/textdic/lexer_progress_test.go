package textdic

import (
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func progressDocuments() *rapid.Generator[string] {
	atoms := rapid.SampledFrom([]string{"a", "Z", "\n", "\r\n", " ", "\t", "\u3000", "\u3007", "\u3021", "\u3038", "\uff11", "\U00016ff4"})
	return rapid.OneOf(rapid.String(), rapid.Map(rapid.SliceOf(atoms), func(parts []string) string {
		return strings.Join(parts, "")
	}))
}

func TestLexer_Property_EveryTokenConsumesInput(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		input := progressDocuments().Draw(t, "input")
		l := newLexer(input)
		for count := 1; ; count++ {
			before := l.input.Len()
			var value yySymType
			token := l.Lex(&value)
			if token == 0 {
				return
			}
			require.LessOrEqual(t, count, len(input)+1)
			require.Less(t, l.input.Len(), before, "token %d consumed no input", token)
		}
	})
}

// A stuck parser leaks the parser mutex on timeout, so the lexer progress
// property provides the primary guarantee.
func TestProcess_Property_Terminates(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		processWithinTimeout(t, progressDocuments().Draw(t, "input"))
	})
}

// processTerminationTimeout guards only against an infinite loop in the lexer or parser.
// Allow time for parallel tests to wait on parserExecMutex under -race and coverage in CI.
const processTerminationTimeout = 30 * time.Second

func processWithinTimeout(t interface {
	Helper()
	Fatalf(string, ...any)
}, input string) ([]ParsedWord, []ValidationError, error) {
	t.Helper()
	type result struct {
		words       []ParsedWord
		diagnostics []ValidationError
		err         error
	}
	done := make(chan result, 1)
	go func() {
		words, diagnostics, err := Process(input)
		done <- result{words, diagnostics, err}
	}()
	timer := time.NewTimer(processTerminationTimeout)
	defer timer.Stop()
	select {
	case got := <-done:
		return got.words, got.diagnostics, got.err
	case <-timer.C:
		t.Fatalf("Process(%q) exceeded %s", input, processTerminationTimeout)
		return nil, nil, nil
	}
}

func TestLexer_JapaneseRangeNumberRunesStartDefinition(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		r    rune
	}{
		{"U+3007 ideographic zero", '\u3007'},
		{"U+3021 Hangzhou one", '\u3021'},
		{"U+3022 Hangzhou two", '\u3022'},
		{"U+3023 Hangzhou three", '\u3023'},
		{"U+3024 Hangzhou four", '\u3024'},
		{"U+3025 Hangzhou five", '\u3025'},
		{"U+3026 Hangzhou six", '\u3026'},
		{"U+3027 Hangzhou seven", '\u3027'},
		{"U+3028 Hangzhou eight", '\u3028'},
		{"U+3029 Hangzhou nine", '\u3029'},
		{"U+3038 Hangzhou ten", '\u3038'},
		{"U+3039 Hangzhou twenty", '\u3039'},
		{"U+303A Hangzhou thirty", '\u303a'},
		{"U+FF10 fullwidth zero", '\uff10'},
		{"U+FF11 fullwidth one", '\uff11'},
		{"U+FF12 fullwidth two", '\uff12'},
		{"U+FF13 fullwidth three", '\uff13'},
		{"U+FF14 fullwidth four", '\uff14'},
		{"U+FF15 fullwidth five", '\uff15'},
		{"U+FF16 fullwidth six", '\uff16'},
		{"U+FF17 fullwidth seven", '\uff17'},
		{"U+FF18 fullwidth eight", '\uff18'},
		{"U+FF19 fullwidth nine", '\uff19'},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			l := newLexer("one " + string(tc.r) + "\n")
			for _, want := range []tokenRecord{{WORD, "one", 1}, {DEFINITION, string(tc.r), 1}, {NEWLINE, "", 0}, {0, "", 0}} {
				var value yySymType
				tok := l.Lex(&value)
				require.Equal(t, want, tokenRecord{tok, value.str, value.line})
			}
		})
	}
}

func TestLexer_AllNumberRunesInJapaneseRangesMakeProgress(t *testing.T) {
	t.Parallel()
	classifier := newLexer("")
	count := 0
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if !unicode.IsNumber(r) || !classifier.isJapanese(r) {
			continue
		}
		count++
		l := newLexer(string(r))
		var value yySymType
		require.NotZero(t, l.Lex(&value), "unexpected EOF for %U", r)
		require.Zero(t, l.input.Len(), "first token left %U unread", r)
	}
	require.GreaterOrEqual(t, count, 23)
}

func TestProcess_FullwidthDigitDefinition_Regression(t *testing.T) {
	t.Parallel()
	words, diagnostics, err := processWithinTimeout(t, "one \uff11\u3064\n")
	require.NoError(t, err)
	require.Empty(t, diagnostics)
	require.Equal(t, []ParsedWord{{Front: "one", Back: "\uff11\u3064", Line: 1}}, words)
}

func TestProcess_LeadingFullwidthDigitLineIsBackOnlySkip(t *testing.T) {
	t.Parallel()
	words, diagnostics, err := processWithinTimeout(t, "\uff11\u3064\n")
	require.NoError(t, err)
	require.Empty(t, words)
	require.Len(t, diagnostics, 1)
	require.Equal(t, SkipKindBackOnly, diagnostics[0].Kind)
}
