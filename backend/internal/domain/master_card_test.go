package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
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
		require.Equal(t, "mcg", c.MasterCardgroupID)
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

// TestNewMasterCard_IDFailure pins the id-generation failure path through the
// newV7 test seam; ParseCardText runs first, so valid text reaches NewID.
func TestNewMasterCard_IDFailure(t *testing.T) {
	orig := newV7
	newV7 = func() (uuid.UUID, error) { return uuid.UUID{}, errors.New("crypto/rand unavailable") }
	t.Cleanup(func() { newV7 = orig })

	now := time.Date(2026, 4, 26, 0, 0, 0, 0, time.UTC)
	c, err := NewMasterCard("mcg", "front", "back", 0, now)
	require.Nil(t, c)
	require.Error(t, err)
	require.Contains(t, err.Error(), "master card: new id")
	require.Contains(t, err.Error(), "domain: new uuid v7")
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
			require.Equal(t, tc.want, tc.card.BelongsToMasterCardgroup(tc.masterCardgroupID))
		})
	}
}

func TestNewMasterCardFromValidated(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 4, 26, 0, 0, 0, 0, time.UTC)

	t.Run("valid text constructs a fully-formed master card", func(t *testing.T) {
		t.Parallel()

		c, err := NewMasterCardFromValidated("mcg-1", CardText("  raw  "), CardText("back"), 7, now)
		require.NoError(t, err)
		require.NotEmpty(t, c.ID, "constructor must generate an ID")
		require.Equal(t, "mcg-1", c.MasterCardgroupID)
		require.Equal(t, CardFace{Front: "  raw  ", Back: "back"}, c.CardFace)
		require.Equal(t, 7, c.Position)
		require.Equal(t, now, c.CreatedAt)
		require.Equal(t, now, c.UpdatedAt)
	})

	t.Run("zero front propagates the face error", func(t *testing.T) {
		t.Parallel()

		var front CardText
		c, err := NewMasterCardFromValidated("mcg-1", front, CardText("back"), 7, now)
		require.ErrorIs(t, err, ErrCardFrontRequired)
		require.Nil(t, c)
	})
}

// TestNewMasterCardFromValidated_IDFailure pins the id-generation failure path
// through the newV7 test seam; the non-zero VO checks run first, so valid VOs
// reach NewID.
func TestNewMasterCardFromValidated_IDFailure(t *testing.T) {
	orig := newV7
	newV7 = func() (uuid.UUID, error) { return uuid.UUID{}, errors.New("crypto/rand unavailable") }
	t.Cleanup(func() { newV7 = orig })

	now := time.Date(2026, 4, 26, 0, 0, 0, 0, time.UTC)
	c, err := NewMasterCardFromValidated("mcg", CardText("front"), CardText("back"), 0, now)
	require.Nil(t, c)
	require.Error(t, err)
	require.Contains(t, err.Error(), "master card: new id")
	require.Contains(t, err.Error(), "domain: new uuid v7")
}
