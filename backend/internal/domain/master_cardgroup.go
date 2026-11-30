package domain

import (
	"errors"
	"time"

	"github.com/rotisserie/eris"
)

// ErrMasterCardgroupEmpty is returned by Publish when the deck holds no cards.
var ErrMasterCardgroupEmpty = errors.New("master cardgroup: cannot publish a deck with no cards")

// MasterCardgroupStatus is the publication lifecycle state of a master cardgroup.
// The zero value (MasterCardgroupStatus("")) is invalid; use MasterStatusDraft or
// MasterStatusPublished.
type MasterCardgroupStatus string

const (
	MasterStatusDraft     MasterCardgroupStatus = "draft"
	MasterStatusPublished MasterCardgroupStatus = "published"
)

// IsValid reports whether s is a recognised MasterCardgroupStatus constant.
func (s MasterCardgroupStatus) IsValid() bool {
	return s == MasterStatusDraft || s == MasterStatusPublished
}

// MasterCardgroup is the admin-managed template for a deck of cards. It is
// distinct from the user-owned Cardgroup aggregate: a MasterCardgroup lives in
// the master catalog and is never directly owned by an end user.
//
// Name is a CardgroupName so the same grapheme-cluster length invariant
// (1..CardgroupNameMax) applies without duplicating validation logic. Description
// is a Description value object carrying the optional, grapheme-bounded
// (0..DescriptionMax) text invariant, mirroring User.Bio. Status is a value object
// (MasterCardgroupStatus) whose transitions are owned by the Publish / Unpublish
// methods below. The remaining fields (IsDefaultStarter, SortOrder) are free-form
// with no Parse or bound to protect. The admin update path (usecase.UpdateMaster)
// parses Name through ParseCardgroupName and Description through ParseDescription at
// their single seams and assigns the free-form fields directly into the repository
// patch.
type MasterCardgroup struct {
	ID               string
	Name             CardgroupName
	Description      Description
	Version          int
	Status           MasterCardgroupStatus
	IsDefaultStarter bool
	SortOrder        int
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// NewMasterCardgroup constructs a MasterCardgroup with a fresh UUID v7 ID.
// CreatedAt and UpdatedAt are both stamped with now; batch callers pass one
// shared instant for the whole batch. The Draft/Version=1 invariant is sealed
// here, while name and description validation happens upstream. It returns a
// wrapped error when ID generation fails.
func NewMasterCardgroup(
	name CardgroupName,
	description Description,
	isDefaultStarter bool,
	sortOrder int,
	now time.Time,
) (*MasterCardgroup, error) {
	id, err := NewID()
	if err != nil {
		return nil, eris.Wrap(err, "master cardgroup: new id")
	}
	return &MasterCardgroup{
		ID:               id,
		Name:             name,
		Description:      description,
		Version:          1,
		Status:           MasterStatusDraft,
		IsDefaultStarter: isDefaultStarter,
		SortOrder:        sortOrder,
		CreatedAt:        now,
		UpdatedAt:        now,
	}, nil
}

// IsPublished reports whether the master cardgroup is in the published state.
func (m *MasterCardgroup) IsPublished() bool {
	return m.Status == MasterStatusPublished
}

// IsCatalogVisible reports whether the master cardgroup is published and holds
// at least one card.
func (m *MasterCardgroup) IsCatalogVisible(cardCount int) bool {
	return m.IsPublished() && cardCount > 0
}

// Publish rejects decks with no cards, even if already published. For a deck
// with cards, it is idempotent and increments the version on publication.
func (m *MasterCardgroup) Publish(cardCount int) error {
	if cardCount <= 0 {
		return ErrMasterCardgroupEmpty
	}
	if m.IsPublished() {
		return nil
	}
	m.Status = MasterStatusPublished
	m.Version++
	return nil
}

// Unpublish transitions the master cardgroup back to the draft state. The
// version is deliberately left unchanged — only Publish bumps it — so the
// version counter tracks publication events, not unpublications.
func (m *MasterCardgroup) Unpublish() {
	m.Status = MasterStatusDraft
}
