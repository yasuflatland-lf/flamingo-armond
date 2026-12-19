// Package textdic_test exercises the goyacc grammar (grammar.y) and the
// hand-written lexer (lexer.go) end-to-end via the public Process API.
package textdic_test

import (
	"testing"

	"backend/internal/textdic"
)

func TestGrammar_FrontOnlyLineIsSkippedInPlace(t *testing.T) {
	t.Parallel()

	// A bare WORD line ("orphan") has no DEFINITION. The `entry: WORD`
	// production records a front-only skip and parsing continues on the
	// next line; subsequent lines must keep their original line numbers.
	input := "alpha " + defDog + "\n" +
		"orphan\n" +
		"beta " + defCat + "\n" +
		"gamma " + defBird + "\n"

	words, errs, err := textdic.Process(input)
	if err != nil {
		t.Fatalf("unexpected fatal error: %v", err)
	}

	// The lines after the skipped row must be emitted with their original
	// line numbers.
	fronts := make(map[string]int, len(words))
	for _, w := range words {
		fronts[w.Front] = w.Line
	}

	for _, want := range []struct {
		front string
		line  int
	}{
		{"beta", 3},
		{"gamma", 4},
	} {
		got, ok := fronts[want.front]
		if !ok {
			t.Errorf("expected %q to be parsed after the skipped row, but it was missing (got %+v)", want.front, words)
			continue
		}
		if got != want.line {
			t.Errorf("%q line: got %d want %d", want.front, got, want.line)
		}
	}

	// "orphan" must never be reported as a successful word.
	if _, ok := fronts["orphan"]; ok {
		t.Errorf("malformed row should not yield a word, got %+v", words)
	}

	// The malformed row must surface as a skipped validation error.
	if !hasValidationError(errs, 2, "skipped: front-only line (no definition)") {
		t.Errorf("expected skipped front-only line on line 2, got %+v", errs)
	}
}

func TestProcess_WhitespaceOnlyIsEmptyPayload(t *testing.T) {
	t.Parallel()

	want := textdic.ValidationError{Line: 1, Message: "empty payload", Kind: textdic.SkipKindHard}
	for _, input := range []string{" ", "\t", "\n", "\r", "\u3000", "   \n  \t  \n  "} {
		words, errs, err := textdic.Process(input)
		if err != nil {
			t.Errorf("Process(%q): unexpected fatal error: %v", input, err)
			continue
		}
		if len(words) != 0 {
			t.Errorf("Process(%q): expected 0 words, got %+v", input, words)
		}
		if len(errs) != 1 || errs[0] != want {
			t.Errorf("Process(%q): expected exactly one diagnostic %+v, got %+v", input, want, errs)
		}
	}
}
