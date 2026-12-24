package domain

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNewCard(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 4, 26, 0, 0, 0, 0, time.UTC)

	t.Run("valid input constructs a fully-formed card", func(t *testing.T) {
		t.Parallel()

		c, err := NewCard("cg-1", "  front  ", "back", 7, now)
		require.NoError(t, err)
		require.NotEmpty(t, c.ID, "constructor must generate an ID")
		require.Equal(t, CardgroupID("cg-1"), c.CardgroupID)
		require.Equal(t, CardFace{Front: "front", Back: "back"}, c.CardFace)
		require.Equal(t, 7, c.Position)
		require.Equal(t, now, c.CreatedAt)
		require.Equal(t, now, c.UpdatedAt)
	})

	t.Run("missing front propagates the face error", func(t *testing.T) {
		t.Parallel()

		c, err := NewCard("cg-1", "", "back", 7, now)
		require.ErrorIs(t, err, ErrCardFrontRequired)
		require.Nil(t, c)
	})
}

func TestNewFSRSStateForNewCard(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 4, 26, 0, 0, 0, 0, time.UTC)
	got := NewFSRSStateForNewCard(now)

	require.Equal(t, now, got.Due)
	require.Equal(t, 2.5, got.Stability)
	require.Equal(t, 5.0, got.Difficulty)
	require.Zero(t, got.ScheduledDays)
	require.Zero(t, got.Reps)
	require.Zero(t, got.Lapses)
	require.Equal(t, FSRSPhaseNew, got.Phase)
	require.Equal(t, now, got.LastReview)
}

func TestRatingFromSwipe(t *testing.T) {
	t.Parallel()

	cases := []struct {
		rating  int
		want    Rating
		wantErr bool
	}{
		{rating: 1, want: RatingAgain},
		{rating: 2, want: RatingHard},
		{rating: 4, want: RatingEasy},
		{rating: 0, wantErr: true},
		{rating: 3, wantErr: true},
		{rating: 5, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("rating_%d", tc.rating), func(t *testing.T) {
			t.Parallel()
			got, err := RatingFromSwipe(tc.rating)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}
