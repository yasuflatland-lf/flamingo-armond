package domain

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestForgottenReviewSlots(t *testing.T) {
	t.Parallel()
	for slots, want := range map[int]int{-1: 0, 0: 0, 1: 1, 4: 1, 5: 1, 9: 1, 10: 2, 16: 3, 20: 4, 100: 20} {
		require.Equal(t, want, ForgottenReviewSlots(slots), "slots %d", slots)
	}
}

func queueReviews(n int) []DueCard {
	cards := make([]DueCard, n)
	for i := range cards {
		cards[i].Card = &Card{ID: CardID(fmt.Sprintf("a%d", i+1))}
	}
	return cards
}

func TestLearnQueueCandidates_ReviewsForSlots(t *testing.T) {
	t.Parallel()
	d := queueReviews(30)
	for _, tc := range []struct {
		name               string
		strongest, weakest []DueCard
		slots              int
		want               []string
	}{
		{"disjoint", d[:20], []DueCard{d[29], d[28], d[27], d[26]}, 20, []string{
			"a30", "a1", "a2", "a3", "a4",
			"a29", "a5", "a6", "a7", "a8",
			"a28", "a9", "a10", "a11", "a12",
			"a27", "a13", "a14", "a15", "a16"}},
		{"overlap", d[:10], []DueCard{d[9], d[8], d[7], d[6]}, 10, []string{"a10", "a1", "a2", "a3", "a4", "a9", "a5", "a6", "a7", "a8"}},
		{"same IDs in both orders", d[:5], queueReviews(1), 5, []string{"a1", "a2", "a3", "a4", "a5"}},
		{"one", d[:1], d[:1], 1, []string{"a1"}},
		{"no weakest", d[:10], nil, 3, []string{"a1", "a2", "a3"}},
		{"zero", d[:10], d[:1], 0, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := LearnQueueCandidates{StrongestReviews: tc.strongest, WeakestReviews: tc.weakest}
			got := c.ReviewsForSlots(tc.slots)
			ids := make([]string, len(got))
			for i, d := range got {
				ids[i] = string(d.Card.ID)
			}
			require.Equal(t, tc.want, ids)
		})
	}
}

func TestLearnQueueCandidates_ReviewsForSlots_Property(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		d := queueReviews(rapid.IntRange(0, 60).Draw(t, "due"))
		limit := rapid.IntRange(1, 100).Draw(t, "limit")
		reversed := slices.Clone(d)
		slices.Reverse(reversed)
		c := LearnQueueCandidates{StrongestReviews: d[:min(limit, len(d))], WeakestReviews: reversed[:min(ForgottenReviewSlots(limit), len(d))]}
		for slots := 0; slots <= len(c.StrongestReviews); slots++ {
			got := c.ReviewsForSlots(slots)
			require.Len(t, got, slots)
			count := min(ForgottenReviewSlots(slots), len(c.WeakestReviews))
			seen := map[CardID]bool{}
			next := 0
			for i, card := range got {
				id := card.Card.ID
				require.False(t, seen[id], "duplicate %s", id)
				seen[id] = true
				if i%5 == 0 && i/5 < count {
					require.Equal(t, d[len(d)-1-i/5].Card.ID, id)
				} else {
					require.Equal(t, d[next].Card.ID, id)
					next++
				}
			}
		}
	})
}
