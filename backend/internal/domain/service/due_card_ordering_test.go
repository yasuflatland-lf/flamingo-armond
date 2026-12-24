package service

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"backend/internal/domain"
)

func dueCard(id string, state domain.FSRSPhase, due time.Time) domain.DueCard {
	return domain.DueCard{
		Card:     &domain.Card{ID: domain.CardID(id)},
		Schedule: &domain.UserCardFSRS{State: domain.FSRSState{Phase: state, Due: due}},
	}
}

func cardIDs(cards []domain.DueCard) []string {
	out := make([]string, len(cards))
	for i, card := range cards {
		out[i] = string(card.Card.ID)
	}
	return out
}

func TestOrderingPolicy_Compose_Empty(t *testing.T) {
	t.Parallel()
	for _, c := range []domain.LearnQueueCandidates{{}, {NewCards: []domain.DueCard{}, StrongestReviews: []domain.DueCard{}, WeakestReviews: []domain.DueCard{}}} {
		require.Equal(t, []domain.DueCard{}, NewOrderingPolicy().Compose(c, domain.DefaultNewCardRatio, 20))
	}
}

func TestOrderingPolicy_Compose_MixedCompositionSlots(t *testing.T) {
	t.Parallel()
	var c domain.LearnQueueCandidates
	for i := range 20 {
		c.StrongestReviews = append(c.StrongestReviews, dueCard(fmt.Sprintf("rev-%d", i), domain.FSRSPhaseReview, time.Time{}))
	}
	for i := range 4 {
		c.WeakestReviews = append(c.WeakestReviews, dueCard(fmt.Sprintf("weak-%d", i), domain.FSRSPhaseReview, time.Time{}))
	}
	for i := range 8 {
		c.NewCards = append(c.NewCards, dueCard(fmt.Sprintf("new-%d", i), domain.FSRSPhaseNew, time.Time{}))
	}
	got := NewOrderingPolicy().Compose(c, domain.DefaultNewCardRatio, 20)
	require.Len(t, got, 20)
	var reviews []domain.DueCard
	for i, d := range got {
		if i%5 == 2 {
			require.Equal(t, c.NewCards[i/5], d)
		} else {
			reviews = append(reviews, d)
		}
	}
	require.Equal(t, []string{"weak-0", "rev-0", "rev-1", "rev-2", "rev-3", "weak-1", "rev-4", "rev-5", "rev-6", "rev-7", "weak-2", "rev-8", "rev-9", "rev-10", "rev-11", "rev-12"}, cardIDs(reviews))
}

func TestOrderingPolicy_Compose_PanicsOnNilCard(t *testing.T) {
	t.Parallel()
	bad := []domain.DueCard{{Card: nil}}
	for _, c := range []domain.LearnQueueCandidates{{NewCards: bad}, {StrongestReviews: bad}, {WeakestReviews: bad}} {
		require.PanicsWithValue(t, "domain/service: OrderingPolicy.Compose: DueCard.Card must not be nil", func() { NewOrderingPolicy().Compose(c, domain.DefaultNewCardRatio, 20) })
	}
}

func TestOrderingPolicy_Compose_TruncatesToLimit(t *testing.T) {
	t.Parallel()
	cards := []domain.DueCard{{Card: &domain.Card{ID: "a"}}, {Card: &domain.Card{ID: "b"}}, {Card: &domain.Card{ID: "c"}}}
	for i := range len(cards) + 1 {
		c := domain.LearnQueueCandidates{NewCards: cards[:i], StrongestReviews: cards[i:]}
		for limit := range 6 {
			require.Len(t, NewOrderingPolicy().Compose(c, domain.DefaultNewCardRatio, limit), min(limit, len(c.NewCards)+len(c.StrongestReviews)))
		}
	}
}

func TestInterleave_PanicsOnNonPositiveRatios(t *testing.T) {
	t.Parallel()

	base := time.Date(2026, 5, 20, 9, 0, 0, 0, time.UTC)
	newC := []domain.DueCard{dueCard("new-0", domain.FSRSPhaseNew, base)}
	reviewC := []domain.DueCard{dueCard("rev-0", domain.FSRSPhaseReview, base)}

	require.Panics(t, func() { interleave(newC, reviewC, 0, 1) },
		"zero nRatio must panic")
	require.Panics(t, func() { interleave(newC, reviewC, 4, 0) },
		"zero rRatio must panic")
}
