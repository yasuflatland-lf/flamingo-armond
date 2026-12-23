package textdic_test

import (
	"testing"

	"backend/internal/textdic"
)

func TestGrammar_FrontOnlyLineIsSkippedInPlace(t *testing.T) {
	t.Parallel()

	input := "alpha " + defDog + "\n" +
		"orphan\n" +
		"beta " + defCat + "\n" +
		"gamma " + defBird + "\n"

	words, errs := textdic.Process(input)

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

	if _, ok := fronts["orphan"]; ok {
		t.Errorf("malformed row should not yield a word, got %+v", words)
	}

	if !hasValidationError(errs, 2, "skipped: front-only line (no definition)") {
		t.Errorf("expected skipped front-only line on line 2, got %+v", errs)
	}
}

func TestProcess_WhitespaceOnlyIsEmptyPayload(t *testing.T) {
	t.Parallel()

	want := textdic.ValidationError{Line: 1, Message: "empty payload", Kind: textdic.SkipKindHard}
	for _, input := range []string{" ", "\t", "\n", "\r", "\u3000", "   \n  \t  \n  "} {
		words, errs := textdic.Process(input)
		if len(words) != 0 {
			t.Errorf("Process(%q): expected 0 words, got %+v", input, words)
		}
		if len(errs) != 1 || errs[0] != want {
			t.Errorf("Process(%q): expected exactly one diagnostic %+v, got %+v", input, want, errs)
		}
	}
}
