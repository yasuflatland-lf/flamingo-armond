package textdic

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLexer_UnrecognizedCharEmitsNewlineForRecovery(t *testing.T) {
	t.Parallel()

	l := newLexer("  @broken \t\r\nword \u72ac\r\n\nlast")
	value := yySymType{str: "stale", line: -1}
	for _, want := range []lexToken{
		{NEWLINE, "", 1},
		{WORD, "word", 2}, {DEFINITION, "\u72ac", 2}, {NEWLINE, "", 2},
		{NEWLINE, "", 3},
		{WORD, "last", 4}, {NEWLINE, "", 4},
	} {
		tok := l.Lex(&value)
		require.Equal(t, want, lexToken{tok, value.str, value.line})
		require.Equal(t, want.line, l.tokenLine)
	}
	require.Zero(t, l.Lex(&value))
	require.Equal(t, []error{parseError{
		Line: 1, Message: "unrecognized character '@'", Kind: SkipKindUnrecognized, Snippet: "@broken",
	}}, l.errors)
}
