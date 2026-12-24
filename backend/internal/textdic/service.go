package textdic

import "strings"

type ParsedWord struct {
	Front string
	Back  string
	Line  int
}

type SkipKind uint8

const (
	SkipKindHard SkipKind = iota + 1
	SkipKindFrontOnly
	SkipKindBackOnly
	SkipKindUnrecognized
)

type ValidationError struct {
	Line    int
	Message string
	Kind    SkipKind
	Snippet string
}

func Process(input string) ([]ParsedWord, []ValidationError) {
	input = normalizeInput(input)

	if strings.TrimSpace(input) == "" {
		return []ParsedWord{}, []ValidationError{{Line: 1, Message: "empty payload", Kind: SkipKindHard, Snippet: ""}}
	}

	nodes, rawErrs := runParse(newLexer(input))

	words := make([]ParsedWord, 0, len(nodes))
	for _, n := range nodes {
		if n.Word == "" {
			continue
		}
		words = append(words, ParsedWord{Front: n.Word, Back: n.Definition, Line: n.Line})
	}

	errs := make([]ValidationError, 0, len(rawErrs))
	for _, e := range rawErrs {
		// Direct conversion makes field additions or reordering fail at compile time, prompting a review of the public wire type.
		errs = append(errs, ValidationError(e))
	}
	return words, errs
}
