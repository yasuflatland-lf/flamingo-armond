package domain

import (
	"errors"
	"time"

	"github.com/rotisserie/eris"
)

var ErrMasterCardgroupEmpty = errors.New("master cardgroup: cannot publish a deck with no cards")

type MasterCardgroupStatus string

const (
	MasterStatusDraft     MasterCardgroupStatus = "draft"
	MasterStatusPublished MasterCardgroupStatus = "published"
)

func (s MasterCardgroupStatus) IsValid() bool {
	return s == MasterStatusDraft || s == MasterStatusPublished
}

type MasterCardgroup struct {
	ID               MasterCardgroupID
	Name             CardgroupName
	Description      Description
	Version          int
	Status           MasterCardgroupStatus
	IsDefaultStarter bool
	SortOrder        int
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

func NewDraftMasterCardgroup(name CardgroupName, now time.Time) (*MasterCardgroup, error) {
	return NewMasterCardgroup(name, Description{}, false, 0, now)
}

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
		ID:               MasterCardgroupID(id),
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

func (m *MasterCardgroup) IsPublished() bool {
	return m.Status == MasterStatusPublished
}

func (m *MasterCardgroup) IsCatalogVisible(cardCount int) bool {
	return m.IsPublished() && cardCount > 0
}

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

// The version counter tracks publication events.
func (m *MasterCardgroup) Unpublish() {
	m.Status = MasterStatusDraft
}
