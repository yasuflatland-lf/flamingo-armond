package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNewMasterCard(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 4, 26, 0, 0, 0, 0, time.UTC)

	t.Run("valid input constructs a fully-formed master card", func(t *testing.T) {
		t.Parallel()

		c, err := NewMasterCard("mcg", "  front  ", "back", 3, now)
		require.NoError(t, err)
		require.NotEmpty(t, c.ID, "constructor must generate an ID")
		require.Equal(t, MasterCardgroupID("mcg"), c.MasterCardgroupID)
		require.Equal(t, CardFace{Front: "front", Back: "back"}, c.CardFace)
		require.Equal(t, 3, c.Position)
		require.Equal(t, now, c.CreatedAt)
		require.Equal(t, now, c.UpdatedAt)
	})

	t.Run("missing front propagates the face error", func(t *testing.T) {
		t.Parallel()

		c, err := NewMasterCard("mcg", "", "back", 3, now)
		require.ErrorIs(t, err, ErrCardFrontRequired)
		require.Nil(t, c)
	})
}

func TestMasterCardBelongsToMasterCardgroup(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name              string
		card              MasterCard
		masterCardgroupID string
		want              bool
	}{
		{
			name:              "matching master cardgroup returns true",
			card:              MasterCard{MasterCardgroupID: "mcg-1"},
			masterCardgroupID: "mcg-1",
			want:              true,
		},
		{
			name:              "empty masterCardgroupID returns false",
			card:              MasterCard{MasterCardgroupID: "mcg-1"},
			masterCardgroupID: "",
			want:              false,
		},
		{
			name:              "mismatched masterCardgroupID returns false",
			card:              MasterCard{MasterCardgroupID: "mcg-1"},
			masterCardgroupID: "mcg-2",
			want:              false,
		},
		{
			name:              "both empty returns false",
			card:              MasterCard{MasterCardgroupID: ""},
			masterCardgroupID: "",
			want:              false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, tc.card.BelongsToMasterCardgroup(MasterCardgroupID(tc.masterCardgroupID)))
		})
	}
}
