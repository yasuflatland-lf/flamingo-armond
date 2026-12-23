package textdic

import (
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/rotisserie/eris"
)

type ParsedWord struct {
	Front string
	Back  string
	Line  int
}

type SkipKind uint8

const (
	SkipKindUnknown SkipKind = iota
	SkipKindHard
	SkipKindFrontOnly
	SkipKindBackOnly
	SkipKindUnrecognized
)

func (k SkipKind) String() string {
	switch k {
	case SkipKindHard:
		return "HARD"
	case SkipKindFrontOnly:
		return "FRONT_ONLY"
	case SkipKindBackOnly:
		return "BACK_ONLY"
	case SkipKindUnrecognized:
		return "UNRECOGNIZED"
	default:
		return "UNKNOWN"
	}
}

type ValidationError struct {
	Line    int
	Message string
	Kind    SkipKind
	Snippet string
}

func Process(input string) (words []ParsedWord, errs []ValidationError, err error) {
	input = normalizeInput(input)
	// Re-panic programmer errors so tests and CI surface them.
	defer func() {
		if r := recover(); r != nil {
			if rt, ok := r.(runtime.Error); ok {
				panic(rt)
			}
			err = eris.Errorf("textdic: parser panic: %v\n%s", r, debug.Stack())
		}
	}()

	if strings.TrimSpace(input) == "" {
		return []ParsedWord{}, []ValidationError{{Line: 1, Message: "empty payload", Kind: SkipKindHard, Snippet: ""}}, nil
	}

	nodes, rawErrs := runParse(newLexer(input))

	words = make([]ParsedWord, 0, len(nodes))
	for _, n := range nodes {
		if n.Word == "" {
			continue
		}
		words = append(words, ParsedWord{Front: n.Word, Back: n.Definition, Line: n.Line})
	}

	errs = make([]ValidationError, 0, len(rawErrs))
	for _, e := range rawErrs {
		if pe, ok := e.(parseError); ok {
			// Direct conversion makes field additions or reordering fail at compile time, prompting a review of the public wire type.
			errs = append(errs, ValidationError(pe))
			continue
		}
		errs = append(errs, ValidationError{Line: 0, Message: e.Error(), Kind: SkipKindHard, Snippet: ""})
	}
	return words, errs, nil
}
