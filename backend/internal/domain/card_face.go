package domain

import (
	"errors"

	"github.com/rotisserie/eris"
)

const CardTextMax = 500

// Card text validation sentinels. The bound-free reasons use plain errors.New so
// errors.Is matches by identity rather than by eris's message equality; the
// bound-carrying reasons stay on eris.Errorf so the exported CardTextMax and the
// message cannot drift apart.
var (
	ErrCardFrontRequired = errors.New("card: front is required")
	ErrCardFrontTooLong  = eris.Errorf("card: front exceeds %d characters", CardTextMax)
	ErrCardBackRequired  = errors.New("card: back is required")
	ErrCardBackTooLong   = eris.Errorf("card: back exceeds %d characters", CardTextMax)
)

// CardFace is a pure value that holds front and back text and has no ID or
// timestamps. Card and MasterCard embed it so the invariant that both sides
// must contain non-zero CardText values lives in one place.
type CardFace struct {
	Front CardText
	Back  CardText
}

// NewCardFace constructs a CardFace by trimming Front and Back through
// ParseCardText and enforcing a length of 1..CardTextMax grapheme clusters on
// each side. It checks the front before the back and returns the field-specific
// required or too-long sentinel for the first invalid side.
func NewCardFace(front, back string) (CardFace, error) {
	frontText, err := ParseCardText(front, ErrCardFrontRequired, ErrCardFrontTooLong)
	if err != nil {
		return CardFace{}, err
	}
	backText, err := ParseCardText(back, ErrCardBackRequired, ErrCardBackTooLong)
	if err != nil {
		return CardFace{}, err
	}
	return CardFace{Front: frontText, Back: backText}, nil
}

// CardFaceFromValidated builds a CardFace from parsed CardText values, storing
// them verbatim without re-validation. It checks the front before the back and
// rejects a zero CardText with the field-specific required sentinel. Use
// NewCardFace for untrusted strings that still need trimming and grapheme-bounds
// validation.
func CardFaceFromValidated(front, back CardText) (CardFace, error) {
	if front == "" {
		return CardFace{}, ErrCardFrontRequired
	}
	if back == "" {
		return CardFace{}, ErrCardBackRequired
	}
	return CardFace{Front: front, Back: back}, nil
}

// UpdateFront updates the face's front text to the supplied value and returns an
// error if the value is the zero CardText. The zero-value guard is defense-in-depth:
// production callers parse the input through ParseCardText before reaching this
// method, so structural invariants (length, non-empty) are enforced at VO construction
// time. This method enforces only the invariant that f.Front must never be the zero
// value. The owning aggregate's UpdatedAt is intentionally not modified here;
// persistence is responsible for stamping the modification timestamp. Card and
// MasterCard expose this method through embedding.
func (f *CardFace) UpdateFront(front CardText) error {
	if front == "" {
		return ErrCardFrontRequired
	}
	f.Front = front
	return nil
}

// UpdateBack mirrors UpdateFront for the back text; see UpdateFront for the
// defense-in-depth rationale and the UpdatedAt non-stamping note.
func (f *CardFace) UpdateBack(back CardText) error {
	if back == "" {
		return ErrCardBackRequired
	}
	f.Back = back
	return nil
}
