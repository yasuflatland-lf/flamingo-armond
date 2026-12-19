package domain

import "strings"

// CardText is the trimmed, grapheme-bounded text used for both Card.Front and
// Card.Back (1..CardTextMax graphemes).
// The zero value (CardText("")) is invalid. Use ParseCardFront or ParseCardBack.
type CardText string

// String returns the underlying string value.
func (c CardText) String() string { return string(c) }

// MatchKey applies Unicode simple lowercasing to mirror citext equality on
// master_cards.front and SQL LOWER() comparisons on cards.front. This requires
// the database LC_CTYPE to use a Unicode-aware UTF-8 locale (excluding C and
// POSIX). TestCardTextMatchKey_AgreesWithPostgresFold pins this parity.
//
// MatchKey accepts any string converted to CardText. Use unvalidated input only
// for comparison and validate it with the appropriate side parser before persistence.
func (c CardText) MatchKey() string { return strings.ToLower(string(c)) }

var cardFrontRule = textRule{max: CardTextMax, required: ErrCardFrontRequired, tooLong: ErrCardFrontTooLong}

// ParseCardFront trims and validates the card front.
func ParseCardFront(s string) (CardText, error) {
	trimmed, err := cardFrontRule.parse(s)
	return CardText(trimmed), err
}

var cardBackRule = textRule{max: CardTextMax, required: ErrCardBackRequired, tooLong: ErrCardBackTooLong}

// ParseCardBack trims and validates the card back.
func ParseCardBack(s string) (CardText, error) {
	trimmed, err := cardBackRule.parse(s)
	return CardText(trimmed), err
}
