package domain

import (
	"time"

	"github.com/rotisserie/eris"
)

type Card struct {
	ID          CardID
	CardgroupID CardgroupID
	CardFace
	CreatedAt time.Time
	UpdatedAt time.Time
	Position  int
}

func NewCard(cardgroupID CardgroupID, front, back string, position int, now time.Time) (*Card, error) {
	face, err := NewCardFace(front, back)
	if err != nil {
		return nil, err
	}
	return newCard(cardgroupID, face, position, now)
}

func NewCardFromValidated(cardgroupID CardgroupID, front, back CardText, position int, now time.Time) (*Card, error) {
	face, err := CardFaceFromValidated(front, back)
	if err != nil {
		return nil, err
	}
	return newCard(cardgroupID, face, position, now)
}

// Construction relies on ownership checks at the usecase boundary.
func newCard(cardgroupID CardgroupID, face CardFace, position int, now time.Time) (*Card, error) {
	id, err := NewID()
	if err != nil {
		return nil, eris.Wrap(err, "card: new id")
	}
	return &Card{
		ID:          CardID(id),
		CardgroupID: cardgroupID,
		CardFace:    face,
		Position:    position,
		CreatedAt:   now,
		UpdatedAt:   now,
	}, nil
}
