package domain

import "strings"

// textRule is the shared trim + grapheme-cap rule behind every user-written text value.
type textRule struct {
	max      int
	required error // nil means an empty value is allowed
	tooLong  error
}

func (r textRule) parse(s string) (string, error) {
	if r.tooLong == nil {
		panic("domain: textRule requires a non-nil tooLong sentinel")
	}
	trimmed := strings.TrimSpace(s)
	n := GraphemeCount(trimmed)
	if n == 0 && r.required != nil {
		return "", r.required
	}
	if n > r.max {
		return "", r.tooLong
	}
	return trimmed, nil
}
