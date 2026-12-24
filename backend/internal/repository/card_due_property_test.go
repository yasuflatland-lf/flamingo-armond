package repository_test

import (
	"cmp"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"backend/internal/domain"
	"backend/internal/repository"
)

func TestCardRepository_LearnAndPractice_Property_MatchModel(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	repo := repository.NewCardRepository(testDB.GORM)
	midnight := time.Date(2026, 5, 13, 0, 0, 0, 0, time.UTC)
	rapid.Check(t, func(rt *rapid.T) {
		now := rapid.SampledFrom([]time.Time{
			midnight, midnight.Add(-time.Microsecond), midnight.Add(time.Microsecond),
			midnight.Add(12 * time.Hour), midnight.Add(24*time.Hour - time.Microsecond),
		}).Draw(rt, "now")
		w := domain.NewLearnWindow(now)
		owner, other := insertAuthUser(t, ctx), insertAuthUser(t, ctx)
		group, extra := insertCardgroup(t, ctx, owner), insertCardgroup(t, ctx, owner)
		count := rapid.IntRange(0, 25).Draw(rt, "count")
		extraCount := rapid.IntRange(0, 3).Draw(rt, "extraCount")
		learnLimit := rapid.IntRange(1, count+1).Draw(rt, "learnLimit")
		practiceLimit := rapid.IntRange(0, count+1).Draw(rt, "practiceLimit")

		create := func(groupID domain.CardgroupID, i int) *domain.Card {
			card := newCard(groupID, fmt.Sprintf("front-%d", i), "back")
			card.CreatedAt = now.Add(-time.Duration(rapid.IntRange(0, 2).Draw(rt, "createdAt")) * time.Hour)
			card.Position = rapid.IntRange(0, 3).Draw(rt, "position")
			require.NoError(rt, repo.Create(ctx, card))
			return card
		}
		seed := func(user, cardID string, due time.Time) *domain.UserCardFSRS {
			record := drawCardSchedule(rt, w, domain.UserID(user), cardID, due)
			require.NoError(rt, upsertUserCardFSRSTx(ctx, testDB.GORM, record))
			return record
		}
		drawDue := func() time.Time {
			offset := rapid.Int64Range(-48*time.Hour.Microseconds(), 48*time.Hour.Microseconds()).Draw(rt, "dueOffset")
			return rapid.SampledFrom([]time.Time{
				w.DueBefore, w.DueBefore.Add(-time.Microsecond), w.DueBefore.Add(time.Microsecond),
				now.Add(time.Duration(offset) * time.Microsecond),
			}).Draw(rt, "due")
		}
		cards := make([]domain.DueCard, count)
		for i := range cards {
			card := create(group.ID, i)
			cards[i].Card = card
			kind := rapid.SampledFrom([]string{"none", "own", "other", "both"}).Draw(rt, "records")
			if kind == "own" || kind == "both" {
				cards[i].Schedule = seed(owner, string(card.ID), drawDue())
			}
			if kind == "other" || kind == "both" {
				seed(other, string(card.ID), drawDue())
			}
		}
		for i := range extraCount {
			card := create(extra.ID, i)
			due := rapid.SampledFrom([]time.Time{now, w.DueBefore.Add(-time.Microsecond)}).Draw(rt, "extraDue")
			seed(owner, string(card.ID), due)
		}

		want, reviews := modelLearnQueue(cards, w, learnLimit)
		practice := modelPracticeSet(cards, w)
		for _, card := range cards {
			id := card.Card.ID
			_, inPractice := practice[string(id)]
			require.False(rt, reviews[string(id)] && inPractice, "overlap for %s", id)
			if card.Schedule != nil && card.Schedule.State.Due.Before(w.DueBefore) {
				require.NotEqual(rt, reviews[string(id)], inPractice, "expected one window for %s", id)
			}
		}

		user := domain.UserID(owner)
		got, err := repo.FindDueCardsForUser(ctx, user, group.ID, w, learnLimit)
		require.NoError(rt, err)
		check := func(name string, expected, actual []domain.DueCard) {
			require.Equal(rt, repoCardIDs(expected), repoCardIDs(actual), name)
			for i, card := range actual {
				requireCardSchedule(rt, expected[i].Schedule, card.Schedule)
			}
		}
		check("strongest", want.StrongestReviews, got.StrongestReviews)
		check("weakest", want.WeakestReviews, got.WeakestReviews)
		check("new", want.NewCards, got.NewCards)

		result, err := repo.FindPracticeCardsForUser(ctx, user, group.ID, w.PracticeReviewedAfter(), practiceLimit)
		require.NoError(rt, err)
		require.Len(rt, result, min(practiceLimit, len(practice)))
		if practiceLimit == 0 {
			require.NotNil(rt, result)
		}
		seen := make(map[string]bool)
		for _, card := range result {
			id := card.Card.ID
			require.Contains(rt, practice, string(id))
			require.False(rt, seen[string(id)], "duplicate practice card %s", id)
			seen[string(id)] = true
			requireCardSchedule(rt, practice[string(id)], card.Schedule)
		}
		if practiceLimit >= len(practice) {
			for id := range practice {
				require.True(rt, seen[id], "missing practice card %s", id)
			}
		}
	})
}

func drawCardSchedule(rt *rapid.T, w domain.LearnWindow, user domain.UserID, cardID string, due time.Time) *domain.UserCardFSRS {
	age := rapid.Int64Range(0, 120*time.Hour.Microseconds()).Draw(rt, "reviewAge")
	last := rapid.SampledFrom([]time.Time{
		w.ReviewedBefore, w.ReviewedBefore.Add(-time.Microsecond), w.ReviewedBefore.Add(time.Microsecond),
		w.Now.Add(-time.Duration(age) * time.Microsecond), {},
	}).Draw(rt, "lastReview")
	phase := rapid.SampledFrom([]domain.FSRSPhase{
		domain.FSRSPhaseLearning, domain.FSRSPhaseReview, domain.FSRSPhaseRelearning,
	}).Draw(rt, "phase")
	reps := rapid.IntRange(1, 100).Draw(rt, "reps")
	return &domain.UserCardFSRS{
		UserID:    user,
		CardID:    domain.CardID(cardID),
		CreatedAt: w.Now.Add(-time.Duration(rapid.IntRange(6, 30).Draw(rt, "recordAgeDays")) * 24 * time.Hour),
		State: domain.FSRSState{
			Phase:         phase,
			Due:           due,
			LastReview:    last,
			Stability:     rapid.SampledFrom([]float64{0.001, 1, 1.2, 2, 20, 100}).Draw(rt, "stability"),
			Difficulty:    float64(rapid.IntRange(1, 10).Draw(rt, "difficulty")),
			Reps:          reps,
			Lapses:        rapid.IntRange(0, reps).Draw(rt, "lapses"),
			ScheduledDays: rapid.IntRange(0, 365).Draw(rt, "scheduledDays"),
		},
	}
}

func requireCardSchedule(rt *rapid.T, want, got *domain.UserCardFSRS) {
	rt.Helper()
	if want == nil {
		require.Nil(rt, got)
		return
	}
	require.NotNil(rt, got)
	actual := *got
	actual.CreatedAt = actual.CreatedAt.UTC()
	actual.State.Due = actual.State.Due.UTC()
	actual.State.LastReview = actual.State.LastReview.UTC()
	require.Equal(rt, *want, actual)
}

func modelLearnQueue(cards []domain.DueCard, w domain.LearnWindow, limit int) (domain.LearnQueueCandidates, map[string]bool) {
	var reviews, fresh []domain.DueCard
	ids := make(map[string]bool)
	for _, card := range cards {
		if card.Schedule == nil {
			fresh = append(fresh, card)
			continue
		}
		state := card.Schedule.State
		if state.Due.Before(w.DueBefore) && state.LastReview.Before(w.ReviewedBefore) {
			reviews = append(reviews, card)
			ids[string(card.Card.ID)] = true
		}
	}
	key := func(state domain.FSRSState) float64 {
		days := (w.Now.UnixMicro() - state.LastReview.UnixMicro()) / 86_400_000_000
		return float64(days) / state.Stability
	}
	ranked := func(direction, n int) []domain.DueCard {
		ordered := slices.Clone(reviews)
		slices.SortFunc(ordered, func(a, b domain.DueCard) int {
			x, y := a.Schedule.State, b.Schedule.State
			return cmp.Or(direction*cmp.Compare(key(x), key(y)), x.Due.Compare(y.Due), cmp.Compare(a.Card.ID, b.Card.ID))
		})
		return ordered[:min(n, len(ordered))]
	}
	slices.SortFunc(fresh, func(a, b domain.DueCard) int {
		return compareCardBatchOrder(a.Card, b.Card)
	})
	return domain.LearnQueueCandidates{
		StrongestReviews: ranked(1, limit),
		WeakestReviews:   ranked(-1, domain.ForgottenReviewSlots(limit)),
		NewCards:         fresh[:min(limit, len(fresh))],
	}, ids
}

func modelPracticeSet(cards []domain.DueCard, w domain.LearnWindow) map[string]*domain.UserCardFSRS {
	practice := make(map[string]*domain.UserCardFSRS)
	for _, card := range cards {
		if card.Schedule != nil && !card.Schedule.State.LastReview.Before(w.PracticeReviewedAfter()) {
			practice[string(card.Card.ID)] = card.Schedule
		}
	}
	return practice
}
