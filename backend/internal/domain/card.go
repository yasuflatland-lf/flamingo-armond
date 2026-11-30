package domain

import (
	"time"

	"github.com/rotisserie/eris"
)

// Card is an aggregate root. It references Cardgroup by ID only; GraphQL
// resolves the cross-aggregate object through a DataLoader.
//
// CardgroupID ownership is enforced at the usecase boundary via
// authorizeCardgroupOrBadInput before a Card is constructed; the domain
// aggregate therefore does not re-check CardgroupID presence in NewCard.
type Card struct {
	ID          string
	CardgroupID CardgroupID
	CardFace
	CreatedAt time.Time
	UpdatedAt time.Time
	// Position persists the card's place within its cardgroup's source
	// document (Notion sync order). It defaults to 0 for cards not created
	// via Notion sync. Learn-session selection uses it as a descending tie-break
	// within a same-instant new-card import batch, favoring the document's end.
	Position int
}

// BelongsToCardgroup reports whether this card belongs to the cardgroup identified by
// cardgroupID. Empty cardgroupID always returns false so callers do not need a redundant
// nil/empty guard.
func (c *Card) BelongsToCardgroup(cardgroupID CardgroupID) bool {
	return cardgroupID != "" && c.CardgroupID == cardgroupID
}

// NewCard constructs a Card, validating and trimming Front and Back through
// NewCardFace and generating a fresh UUID v7 ID. CreatedAt and UpdatedAt are
// both stamped with now; batch callers pass one shared instant for the whole
// batch. It returns a field-specific CardText sentinel on invalid input or a
// wrapped error when ID generation fails.
func NewCard(cardgroupID CardgroupID, front, back string, position int, now time.Time) (*Card, error) {
	face, err := NewCardFace(front, back)
	if err != nil {
		return nil, err
	}
	return newCard(cardgroupID, face, position, now)
}

// NewCardFromValidated builds a Card from parsed CardText values without
// re-validation and rejects their invalid zero value. It generates a fresh UUID
// v7 ID. CreatedAt and UpdatedAt are both stamped with now; batch callers pass
// one shared instant for the whole batch. Use NewCard for untrusted strings that
// still need grapheme-bounds validation.
func NewCardFromValidated(cardgroupID CardgroupID, front, back CardText, position int, now time.Time) (*Card, error) {
	face, err := CardFaceFromValidated(front, back)
	if err != nil {
		return nil, err
	}
	return newCard(cardgroupID, face, position, now)
}

func newCard(cardgroupID CardgroupID, face CardFace, position int, now time.Time) (*Card, error) {
	id, err := NewID()
	if err != nil {
		return nil, eris.Wrap(err, "card: new id")
	}
	return &Card{
		ID:          id,
		CardgroupID: cardgroupID,
		CardFace:    face,
		Position:    position,
		CreatedAt:   now,
		UpdatedAt:   now,
	}, nil
}
