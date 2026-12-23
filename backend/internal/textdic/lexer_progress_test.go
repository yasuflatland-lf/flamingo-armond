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
	atoms := rapid.SampledFrom([]string{"a", "Z", "\n", "\r", "\r\n", " ", "\t", "\u3000", "\u3007", "\u3021", "\u3038", "\uff11", "\U00016ff4"})
	return rapid.OneOf(rapid.String(), rapid.Map(rapid.SliceOf(atoms), func(parts []string) string {
		return strings.Join(parts, "")
	}))
}

func TestLexer_Property_BoundedCallsToEOF(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		input := progressDocuments().Draw(t, "input")
		lines := strings.Count(input, "\n") + strings.Count(input, "\r") - strings.Count(input, "\r\n")
		if input != "" && !strings.HasSuffix(input, "\n") && !strings.HasSuffix(input, "\r") {
			lines++
		}
		l := newLexer(input)
		var value yySymType
		for range lines*3 + 1 {
			if l.Lex(&value) == 0 {
				return
			}
		}
		t.Fatalf("lexer exceeded call limit for %d lines", lines)
	})
}

// A stuck parser leaks the parser mutex on timeout, so the lexer progress property provides the primary guarantee.
func TestProcess_Property_Terminates(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		processWithinTimeout(t, progressDocuments().Draw(t, "input"))
	})
}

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

func TestProcess_JapaneseNumberRunesStartDefinition(t *testing.T) {
	t.Parallel()
	count := 0
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if !unicode.IsNumber(r) || !isJapanese(r) {
			continue
		}
		count++
		words, diagnostics, err := Process("one " + string(r))
		require.NoError(t, err, "%U", r)
		require.Empty(t, diagnostics, "%U", r)
		require.Equal(t, []ParsedWord{{Front: "one", Back: string(r), Line: 1}}, words, "%U", r)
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
