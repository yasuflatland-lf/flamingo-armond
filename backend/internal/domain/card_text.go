package domain

import "strings"

// CardText is the trimmed, grapheme-bounded text used for both Card.Front and
// Card.Back. Caller passes its own field-specific sentinels — VO stays
// field-agnostic (1..CardTextMax graphemes).
// The zero value (CardText("")) is invalid; use ParseCardText to construct.
type CardText string

// String returns the underlying string value.
func (c CardText) String() string { return string(c) }

// MatchKey applies Unicode simple lowercasing to mirror citext equality on
// master_cards.front and SQL LOWER() comparisons on cards.front. This requires
// the database LC_CTYPE to use a Unicode-aware UTF-8 locale (excluding C and
// POSIX). TestCardTextMatchKey_AgreesWithPostgresFold pins this parity.
//
// MatchKey accepts any string converted to CardText. Use unvalidated input only
// for comparison and validate it with ParseCardText before persistence.
func (c CardText) MatchKey() string { return strings.ToLower(string(c)) }

// ParseCardText trims s, counts grapheme clusters, and returns a validated
// CardText. It returns requiredErr when the trimmed input is empty and
// tooLongErr when it exceeds CardTextMax clusters.
func ParseCardText(s string, requiredErr, tooLongErr error) (CardText, error) {
	if requiredErr == nil || tooLongErr == nil {
		panic("domain: ParseCardText requires non-nil requiredErr and tooLongErr sentinels")
	}
	trimmed := strings.TrimSpace(s)
	n := GraphemeCount(trimmed)
	if n < 1 {
		return "", requiredErr
	}
	if n > CardTextMax {
		return "", tooLongErr
	}
	return CardText(trimmed), nil
}
