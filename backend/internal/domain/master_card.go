package domain

import (
	"time"

	"github.com/rotisserie/eris"
)

// MasterCard is a single card within a MasterCardgroup. It references its
// parent by MasterCardgroupID only; cross-aggregate resolution is handled by
// the repository layer.
//
// The embedded CardFace applies the same grapheme-cluster length invariant
// (1..CardTextMax) and field-specific sentinels as Card without duplicating
// validation logic.
type MasterCard struct {
	ID                string
	MasterCardgroupID string
	CardFace
	Position  int
	CreatedAt time.Time
	UpdatedAt time.Time
}

// BelongsToMasterCardgroup mirrors Card.BelongsToCardgroup: it reports whether
// this master card belongs to the master cardgroup identified by
// masterCardgroupID. Empty masterCardgroupID always returns false so callers do
// not need a redundant nil/empty guard.
func (m *MasterCard) BelongsToMasterCardgroup(masterCardgroupID string) bool {
	return masterCardgroupID != "" && m.MasterCardgroupID == masterCardgroupID
}

// NewMasterCard constructs a MasterCard, validating and trimming Front and Back
// through NewCardFace and generating a fresh UUID v7 ID. CreatedAt and
// UpdatedAt are both stamped with now; batch callers pass one shared instant for
// the whole batch. It returns the same field-specific sentinels as NewCard.
func NewMasterCard(masterCardgroupID, front, back string, position int, now time.Time) (*MasterCard, error) {
	face, err := NewCardFace(front, back)
	if err != nil {
		return nil, err
	}
	return newMasterCard(masterCardgroupID, face, position, now)
}

// NewMasterCardFromValidated builds a MasterCard from parsed CardText values
// without re-validation and rejects their invalid zero value. It generates a
// fresh UUID v7 ID. CreatedAt and UpdatedAt are both stamped with now; batch
// callers pass one shared instant for the whole batch. Use NewMasterCard for
// untrusted strings that still need grapheme-bounds validation.
func NewMasterCardFromValidated(masterCardgroupID string, front, back CardText, position int, now time.Time) (*MasterCard, error) {
	face, err := CardFaceFromValidated(front, back)
	if err != nil {
		return nil, err
	}
	return newMasterCard(masterCardgroupID, face, position, now)
}

func newMasterCard(masterCardgroupID string, face CardFace, position int, now time.Time) (*MasterCard, error) {
	id, err := NewID()
	if err != nil {
		return nil, eris.Wrap(err, "master card: new id")
	}
	return &MasterCard{
		ID:                id,
		MasterCardgroupID: masterCardgroupID,
		CardFace:          face,
		Position:          position,
		CreatedAt:         now,
		UpdatedAt:         now,
	}, nil
}
