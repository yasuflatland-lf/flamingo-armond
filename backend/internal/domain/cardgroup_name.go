package domain

// CardgroupName is the user-supplied display name for a cardgroup, trimmed,
// 1..CardgroupNameMax grapheme clusters.
// The zero value (CardgroupName("")) is invalid; use ParseCardgroupName to construct.
type CardgroupName string

var cardgroupNameRule = textRule{max: CardgroupNameMax, required: ErrCardgroupNameRequired, tooLong: ErrCardgroupNameTooLong}

// ParseCardgroupName trims surrounding whitespace from s, counts grapheme
// clusters, and returns a validated CardgroupName or a sentinel error.
// Returns ErrCardgroupNameRequired when the trimmed string is empty, or
// ErrCardgroupNameTooLong when it exceeds CardgroupNameMax grapheme clusters.
func ParseCardgroupName(s string) (CardgroupName, error) {
	trimmed, err := cardgroupNameRule.parse(s)
	return CardgroupName(trimmed), err
}

// String returns the underlying string value of the CardgroupName.
func (c CardgroupName) String() string {
	return string(c)
}
