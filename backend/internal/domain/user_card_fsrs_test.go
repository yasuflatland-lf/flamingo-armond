package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type stubScheduler struct {
	gotState  FSRSState
	gotRating Rating
	gotNow    time.Time
	out       FSRSState
}

func (s *stubScheduler) Apply(state FSRSState, rating Rating, now time.Time) FSRSState {
	s.gotState = state
	s.gotRating = rating
	s.gotNow = now
	return s.out
}

func TestUserCardFSRSOrNew(t *testing.T) {
	t.Parallel()

	createdAt := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
	userID := UserID("u-1")
	cardID := CardID("card-1")

	t.Run("nil record returns the default new-card state", func(t *testing.T) {
		t.Parallel()

		got := UserCardFSRSOrNew(nil, userID, cardID, createdAt)
		want := NewUserCardFSRSForNewCard(userID, cardID, createdAt)

		require.Equal(t, want, got)
		require.Equal(t, userID, got.UserID)
		require.Equal(t, cardID, got.CardID)
		require.Equal(t, FSRSPhaseNew, got.State.Phase)
		require.Equal(t, createdAt, got.State.LastReview)
	})

	t.Run("non-nil record returns the same pointer", func(t *testing.T) {
		t.Parallel()

		existing := NewUserCardFSRSForNewCard(UserID("u-9"), "card-9", createdAt.Add(-time.Hour))
		got := UserCardFSRSOrNew(existing, userID, cardID, createdAt)

		require.Same(t, existing, got)
	})
}

func TestUserCardFSRS_ApplyRating_HappyPath(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 4, 26, 0, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Hour)

	outState := FSRSState{
		Reps:       1,
		Stability:  3.0,
		Difficulty: 4.5,
		Phase:      FSRSPhaseLearning,
		LastReview: t1,
	}
	stub := &stubScheduler{out: outState}

	u := NewUserCardFSRSForNewCard("u1", "c1", t0)
	u.ApplyRating(stub, RatingGood, t1)

	require.Equal(t, outState, u.State)
	require.Equal(t, RatingGood, stub.gotRating)
	require.Equal(t, t1, stub.gotNow)
}
