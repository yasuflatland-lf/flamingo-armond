package domain

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestNewDraftMasterCardgroup_Defaults(t *testing.T) {
	t.Parallel()
	name, err := ParseCardgroupName("English")
	require.NoError(t, err)
	now := time.Unix(123, 0).UTC()

	m, err := NewDraftMasterCardgroup(name, now)
	require.NoError(t, err)
	require.NotEmpty(t, m.ID)
	require.Equal(t, name, m.Name)
	require.Equal(t, MasterStatusDraft, m.Status)
	require.Nil(t, m.Description.Ptr())
	require.False(t, m.IsDefaultStarter)
	require.Zero(t, m.SortOrder)
	require.Equal(t, 1, m.Version)
	require.Equal(t, now, m.CreatedAt)
	require.Equal(t, now, m.UpdatedAt)
}

func TestNewMasterCardgroup(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 4, 26, 0, 0, 0, 0, time.UTC)

	t.Run("constructs a draft master cardgroup at version 1 with fields passed through", func(t *testing.T) {
		t.Parallel()

		name, err := ParseCardgroupName("Starter Deck")
		require.NoError(t, err)

		desc := "an intro deck"

		m, err := NewMasterCardgroup(name, DescriptionFromPtr(&desc), true, 5, now)
		require.NoError(t, err)
		require.NotNil(t, m)

		require.NotEmpty(t, m.ID, "constructor must generate an ID")
		require.Equal(t, name, m.Name)
		require.Equal(t, &desc, m.Description.Ptr())
		require.Equal(t, 1, m.Version, "a new master deck starts at version 1")
		require.Equal(t, MasterStatusDraft, m.Status, "a new master deck starts in draft")
		require.True(t, m.IsDefaultStarter)
		require.Equal(t, 5, m.SortOrder)
		require.False(t, m.CreatedAt.IsZero(), "constructor must stamp CreatedAt")
		require.Equal(t, m.CreatedAt, m.UpdatedAt, "CreatedAt and UpdatedAt must match at construction")
	})

	t.Run("nil optional fields stay nil and defaults hold", func(t *testing.T) {
		t.Parallel()

		name, err := ParseCardgroupName("Minimal")
		require.NoError(t, err)

		m, err := NewMasterCardgroup(name, Description{}, false, 0, now)
		require.NoError(t, err)
		require.Nil(t, m.Description.Ptr())
		require.Equal(t, 1, m.Version)
		require.Equal(t, MasterStatusDraft, m.Status)
		require.False(t, m.IsDefaultStarter)
		require.Equal(t, 0, m.SortOrder)
	})

	t.Run("name length invariant is surfaced upstream via CardgroupName", func(t *testing.T) {
		t.Parallel()

		_, err := ParseCardgroupName(strings.Repeat("a", CardgroupNameMax+1))
		require.ErrorIs(t, err, ErrCardgroupNameTooLong)
	})
}

func TestNewMasterCardgroupUsesProvidedTime(t *testing.T) {
	t.Parallel()

	name, err := ParseCardgroupName("Starter")
	require.NoError(t, err)
	now := time.Unix(0, 0).UTC()
	m, err := NewMasterCardgroup(name, Description{}, false, 0, now)
	require.NoError(t, err)
	require.Equal(t, now, m.CreatedAt)
}

func TestMasterCardgroupStatusIsValid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input MasterCardgroupStatus
		want  bool
	}{
		{"draft", MasterStatusDraft, true},
		{"published", MasterStatusPublished, true},
		{"empty", MasterCardgroupStatus(""), false},
		{"garbage", MasterCardgroupStatus("garbage"), false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, tc.input.IsValid())
		})
	}
}

func TestMasterCardgroupPublish(t *testing.T) {
	t.Parallel()

	t.Run("draft transitions to published and bumps version by one", func(t *testing.T) {
		t.Parallel()
		m := &MasterCardgroup{Name: "n", Status: MasterStatusDraft, Version: 1}
		require.NoError(t, m.Publish(1))
		require.Equal(t, MasterStatusPublished, m.Status)
		require.Equal(t, 2, m.Version, "publish must increment version 1 -> 2")
	})

	t.Run("already published is idempotent and does not bump version", func(t *testing.T) {
		t.Parallel()
		m := &MasterCardgroup{Name: "n", Status: MasterStatusPublished, Version: 5}
		require.NoError(t, m.Publish(1))
		require.Equal(t, MasterStatusPublished, m.Status)
		require.Equal(t, 5, m.Version, "re-publishing an already-published group must not bump version")
	})
}

func TestMasterCardgroup_Publish_EmptyRejected(t *testing.T) {
	t.Parallel()

	for _, status := range []MasterCardgroupStatus{MasterStatusDraft, MasterStatusPublished} {
		t.Run(string(status), func(t *testing.T) {
			t.Parallel()

			m := &MasterCardgroup{Status: status, Version: 3}
			for _, count := range []int{0, -1} {
				require.ErrorIs(t, m.Publish(count), ErrMasterCardgroupEmpty)
				require.Equal(t, status, m.Status)
				require.Equal(t, 3, m.Version)
			}
		})
	}
}

func TestMasterCardgroup_IsCatalogVisible_Property(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(t *rapid.T) {
		status := rapid.OneOf(
			rapid.SampledFrom([]MasterCardgroupStatus{MasterStatusDraft, MasterStatusPublished}),
			rapid.Map(rapid.String(), func(s string) MasterCardgroupStatus { return MasterCardgroupStatus(s) }),
		).Draw(t, "status")
		count := rapid.Int().Draw(t, "card count")
		m := &MasterCardgroup{Status: status}

		require.Equal(t, status == MasterStatusPublished && count > 0, m.IsCatalogVisible(count))
	})
}

func TestMasterCardgroup_Publish_Property(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(t *rapid.T) {
		status := rapid.SampledFrom([]MasterCardgroupStatus{MasterStatusDraft, MasterStatusPublished}).Draw(t, "status")
		count := rapid.IntMin(1).Draw(t, "card count")
		version := rapid.IntRange(1, 1000).Draw(t, "version")
		m := &MasterCardgroup{Status: status, Version: version}

		wantVersion := version
		if status == MasterStatusDraft {
			wantVersion++
		}
		for range 2 {
			require.NoError(t, m.Publish(count))
			require.Equal(t, MasterStatusPublished, m.Status)
			require.Equal(t, wantVersion, m.Version)
		}
	})
}

func TestMasterCardgroupUnpublish(t *testing.T) {
	t.Parallel()

	t.Run("published transitions to draft without changing version", func(t *testing.T) {
		t.Parallel()
		m := &MasterCardgroup{Name: "n", Status: MasterStatusPublished, Version: 3}
		m.Unpublish()
		require.Equal(t, MasterStatusDraft, m.Status)
		require.Equal(t, 3, m.Version, "unpublish must leave version unchanged")
	})

	t.Run("already draft stays draft with version unchanged", func(t *testing.T) {
		t.Parallel()
		m := &MasterCardgroup{Name: "n", Status: MasterStatusDraft, Version: 3}
		m.Unpublish()
		require.Equal(t, MasterStatusDraft, m.Status)
		require.Equal(t, 3, m.Version)
	})
}

func TestMasterCardgroupIsPublished(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		status MasterCardgroupStatus
		want   bool
	}{
		{"published status returns true", MasterStatusPublished, true},
		{"draft status returns false", MasterStatusDraft, false},
		{"empty status returns false", MasterCardgroupStatus(""), false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := &MasterCardgroup{
				Name:   CardgroupName(strings.Repeat("a", 1)),
				Status: tc.status,
			}
			require.Equal(t, tc.want, m.IsPublished())
		})
	}
}
