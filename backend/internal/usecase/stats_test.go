package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rotisserie/eris"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/domain/service"
	"backend/internal/usecase/ucerr"
)

type fakeStatsFSRSRepo struct {
	tallies       []domain.MasteryTally
	struggling    []domain.StrugglingCard
	totals        map[domain.CardgroupID]int
	masteryErr    error
	strugglingErr error
	totalsErr     error
	limit         int
}

func (f *fakeStatsFSRSRepo) TallyMasteryByUser(context.Context, string) ([]domain.MasteryTally, error) {
	return f.tallies, f.masteryErr
}

func (f *fakeStatsFSRSRepo) ListStrugglingCards(_ context.Context, _ string, limit int) ([]domain.StrugglingCard, error) {
	f.limit = limit
	return f.struggling, f.strugglingErr
}

func (f *fakeStatsFSRSRepo) CountCardsByCardgroupForUser(_ context.Context, _ string) (map[domain.CardgroupID]int, error) {
	if f.totalsErr != nil {
		return nil, f.totalsErr
	}
	return f.totals, nil
}

type fakeStatsSwipeRepo struct {
	tallies   []domain.ReviewTally
	err       error
	called    bool
	userIDArg string
	windowArg domain.ReviewTallyWindow
}

func (f *fakeStatsSwipeRepo) TallyReviewsByUser(_ context.Context, userID string, window domain.ReviewTallyWindow) ([]domain.ReviewTally, error) {
	f.called = true
	f.userIDArg = userID
	f.windowArg = window
	if f.err != nil {
		return nil, f.err
	}
	return f.tallies, nil
}

func authedStatsCtx(sub string) context.Context {
	return auth.ContextWithUser(context.Background(), &auth.AuthUser{Sub: sub})
}

func TestStatsUsecase_MyLearningStats_BucketsGlobalAndPerDeck(t *testing.T) {
	t.Parallel()

	repo := &fakeStatsFSRSRepo{
		tallies: []domain.MasteryTally{
			{CardgroupID: "cg1", Tier: domain.TierMature, Count: 1},
			{CardgroupID: "cg1", Tier: domain.TierLearned, Count: 1},
			{CardgroupID: "cg1", Tier: domain.TierInProgress, Count: 1},
			{CardgroupID: "cg2", Tier: domain.TierMature, Count: 1},
			{CardgroupID: "cg2", Tier: domain.TierInProgress, Count: 1},
		},
		totals: map[domain.CardgroupID]int{"cg1": 5, "cg2": 3, "cg3": 2},
	}
	uc := NewStats(repo, &fakeStatsSwipeRepo{}, nil)

	res, err := uc.MyLearningStats(authedStatsCtx("user-1"))
	require.NoError(t, err)
	require.NotNil(t, res)

	assert.Equal(t, 2, res.Mastery.InProgress)
	assert.Equal(t, 1, res.Mastery.Learned)
	assert.Equal(t, 2, res.Mastery.Mature)
	assert.Equal(t, 5, res.Mastery.TotalStudied)
	assert.Equal(t,
		res.Mastery.TotalStudied,
		res.Mastery.InProgress+res.Mastery.Learned+res.Mastery.Mature,
		"tiers are disjoint and cover every studied card")

	byDeck := make(map[domain.CardgroupID]service.DeckMastery, len(res.Decks))
	order := make([]domain.CardgroupID, 0, len(res.Decks))
	for _, d := range res.Decks {
		byDeck[d.CardgroupID] = d
		order = append(order, d.CardgroupID)
	}
	require.Len(t, res.Decks, 3)
	assert.Equal(t, []domain.CardgroupID{"cg1", "cg2", "cg3"}, order)

	assert.Equal(t, service.DeckMastery{CardgroupID: "cg1", TotalCards: 5, LearnedCards: 1, MatureCards: 1}, byDeck["cg1"])
	assert.Equal(t, service.DeckMastery{CardgroupID: "cg2", TotalCards: 3, LearnedCards: 0, MatureCards: 1}, byDeck["cg2"])
	assert.Equal(t, service.DeckMastery{CardgroupID: "cg3", TotalCards: 2, LearnedCards: 0, MatureCards: 0}, byDeck["cg3"],
		"a deck with zero studied cards is still emitted with learned=mature=0")
	for _, d := range res.Decks {
		assert.LessOrEqual(t, d.LearnedCards+d.MatureCards, d.TotalCards,
			"acquired never exceeds the denominator for deck %s", d.CardgroupID)
	}
}

func TestStatsUsecase_MyLearningStats_EmptyHistory(t *testing.T) {
	t.Parallel()
	repo := &fakeStatsFSRSRepo{totals: map[domain.CardgroupID]int{}}
	uc := NewStats(repo, &fakeStatsSwipeRepo{}, nil)

	res, err := uc.MyLearningStats(authedStatsCtx("user-1"))
	require.NoError(t, err)
	assert.Equal(t, service.MasteryBreakdown{}, res.Mastery)
	assert.Empty(t, res.Decks)
	require.NotNil(t, res.StrugglingCards)
	assert.Empty(t, res.StrugglingCards)
}

func TestStatsUsecase_MyLearningStats_Unauthenticated(t *testing.T) {
	t.Parallel()
	uc := NewStats(&fakeStatsFSRSRepo{}, &fakeStatsSwipeRepo{}, nil)

	res, err := uc.MyLearningStats(context.Background())
	require.Error(t, err)
	assert.Nil(t, res)
	assert.True(t, errors.Is(err, ucerr.ErrUnauthenticated),
		"unauthenticated caller returns the bare sentinel, not a wrapped error")
}

func TestStatsUsecase_MyLearningStats_EmptySubUnauthenticated(t *testing.T) {
	t.Parallel()
	uc := NewStats(&fakeStatsFSRSRepo{}, &fakeStatsSwipeRepo{}, nil)

	res, err := uc.MyLearningStats(authedStatsCtx(""))
	require.Error(t, err)
	assert.Nil(t, res)
	assert.True(t, errors.Is(err, ucerr.ErrUnauthenticated))
}

func TestStatsUsecase_MyLearningStats_ListStatesError(t *testing.T) {
	t.Parallel()
	sentinel := eris.New("boom")
	for _, tc := range []struct {
		name string
		repo fakeStatsFSRSRepo
	}{
		{"tally mastery", fakeStatsFSRSRepo{masteryErr: sentinel}},
		{"list struggling cards", fakeStatsFSRSRepo{strugglingErr: sentinel}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			uc := NewStats(&tc.repo, &fakeStatsSwipeRepo{}, nil)
			res, err := uc.MyLearningStats(authedStatsCtx("user-1"))
			require.Nil(t, res)
			require.ErrorIs(t, err, sentinel)
			require.ErrorContains(t, err, "usecase: stats: "+tc.name)
		})
	}
}

func TestStatsUsecase_MyLearningStats_CountError(t *testing.T) {
	t.Parallel()
	sentinel := eris.New("boom")
	uc := NewStats(&fakeStatsFSRSRepo{totalsErr: sentinel}, &fakeStatsSwipeRepo{}, nil)

	res, err := uc.MyLearningStats(authedStatsCtx("user-1"))
	require.Error(t, err)
	assert.Nil(t, res)
	assert.True(t, errors.Is(err, sentinel))
	assert.Contains(t, err.Error(), "usecase: stats: count cards by cardgroup")
}

func TestStatsUsecase_MyLearningStats_WindowsSwipesByStatsWindowDays(t *testing.T) {
	t.Parallel()
	fixedNow := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	swipeRepo := &fakeStatsSwipeRepo{}
	uc := NewStats(&fakeStatsFSRSRepo{totals: map[domain.CardgroupID]int{}}, swipeRepo, fixedClock{now: fixedNow})

	res, err := uc.MyLearningStats(authedStatsCtx("user-1"))
	require.NoError(t, err)
	require.NotNil(t, res)
	require.True(t, swipeRepo.called, "MyLearningStats reads the windowed swipe history")
	assert.Equal(t, "user-1", swipeRepo.userIDArg, "scoped to the caller")
	assert.Equal(t, fixedNow.AddDate(0, 0, -30), swipeRepo.windowArg.Since30)
	assert.Equal(t, fixedNow.AddDate(0, 0, -7), swipeRepo.windowArg.Since7)
	assert.Equal(t, fixedNow.AddDate(0, 0, -365), swipeRepo.windowArg.Since,
		"since == now minus statsWindowDays (365) using the injected clock")
	assert.NotNil(t, res.StrugglingCards, "struggling cards is always a non-nil slice")
	assert.Empty(t, res.StrugglingCards)
}

func TestStatsUsecase_MyLearningStats_WindowCutoffUsesUTCClock(t *testing.T) {
	t.Parallel()
	zone := time.FixedZone("UTC+5", 5*60*60)
	fixedNow := time.Date(2026, 7, 10, 12, 0, 0, 0, zone)
	swipeRepo := &fakeStatsSwipeRepo{}
	uc := NewStats(&fakeStatsFSRSRepo{totals: map[domain.CardgroupID]int{}}, swipeRepo, fixedClock{now: fixedNow})

	res, err := uc.MyLearningStats(authedStatsCtx("user-1"))
	require.NoError(t, err)
	require.NotNil(t, res)
	require.True(t, swipeRepo.called, "MyLearningStats reads the windowed swipe history")
	assert.Equal(t, fixedNow.UTC().AddDate(0, 0, -365), swipeRepo.windowArg.Since,
		"since == now.UTC() minus statsWindowDays (365), not the zoned instant")
	assert.Equal(t, time.UTC, swipeRepo.windowArg.Since.Location(),
		"the cutoff carries the UTC location, pinning the normalization rather than only the instant")
}

func TestStatsUsecase_MyLearningStats_WindowsReflectComputeWindowedMetrics(t *testing.T) {
	t.Parallel()
	fixedNow := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	tallies := []domain.ReviewTally{
		{LearnDay: domain.LearnDayKey(fixedNow), Rating: domain.RatingEasy, Count: 2, DifficultySum: 1, InLast30: true, InLast7: true},
		{LearnDay: domain.LearnDayKey(fixedNow.AddDate(0, 0, -10)), Rating: domain.RatingAgain, Count: 1, DifficultySum: 0.7, InLast30: true},
	}
	swipeRepo := &fakeStatsSwipeRepo{tallies: tallies}
	uc := NewStats(&fakeStatsFSRSRepo{totals: map[domain.CardgroupID]int{}}, swipeRepo, fixedClock{now: fixedNow})

	res, err := uc.MyLearningStats(authedStatsCtx("user-1"))
	require.NoError(t, err)
	require.NotNil(t, res)

	want := service.ComputeWindowedMetrics(tallies)
	assert.Equal(t, want, res.Windows)
}

func TestStatsUsecase_MyLearningStats_StreakCappedAtStatsWindowDays(t *testing.T) {
	t.Parallel()
	// Noon UTC puts each fixture in a distinct learning day and the earliest one exactly on the inclusive cutoff.
	fixedNow := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	tallies := make([]domain.ReviewTally, 0, statsWindowDays+1)
	for daysAgo := 0; daysAgo <= statsWindowDays; daysAgo++ {
		tallies = append(tallies, domain.ReviewTally{
			LearnDay: domain.LearnDayKey(fixedNow.AddDate(0, 0, -daysAgo)), Rating: domain.RatingGood, Count: 1,
			InLast30: daysAgo <= 30, InLast7: daysAgo <= 7, DifficultySum: 0.5,
		})
	}
	swipeRepo := &fakeStatsSwipeRepo{tallies: tallies}
	uc := NewStats(&fakeStatsFSRSRepo{totals: map[domain.CardgroupID]int{}}, swipeRepo, fixedClock{now: fixedNow})

	res, err := uc.MyLearningStats(authedStatsCtx("user-1"))
	require.NoError(t, err)
	require.NotNil(t, res)

	require.Equal(t, fixedNow.AddDate(0, 0, -statsWindowDays), swipeRepo.windowArg.Since,
		"the earliest fixture lands exactly on the inclusive cutoff")
	assert.Equal(t, domain.StudyStreak{Days: statsWindowDays}, res.StudyStreak)
}

func TestStatsUsecase_MyLearningStats_StreakThroughPreviousDay(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	today := domain.StartOfLearnDay(now)
	swipeRepo := &fakeStatsSwipeRepo{tallies: []domain.ReviewTally{
		{LearnDay: domain.LearnDayKey(today.AddDate(0, 0, -1)), Count: 1, Rating: domain.RatingGood},
		{LearnDay: domain.LearnDayKey(today.AddDate(0, 0, -2)), Count: 1, Rating: domain.RatingGood},
	}}
	uc := NewStats(&fakeStatsFSRSRepo{totals: map[domain.CardgroupID]int{}}, swipeRepo, fixedClock{now: now})

	res, err := uc.MyLearningStats(authedStatsCtx("user-1"))
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, domain.StudyStreak{Days: 2, ThroughPreviousDay: true}, res.StudyStreak)
}

func TestStatsUsecase_MyLearningStats_StrugglingCardsFromFSRSRows(t *testing.T) {
	t.Parallel()
	want := []domain.StrugglingCard{{CardID: "z", Lapses: 2}, {CardID: "a", Lapses: 4}}
	repo := &fakeStatsFSRSRepo{struggling: append([]domain.StrugglingCard(nil), want...)}
	uc := NewStats(repo, &fakeStatsSwipeRepo{}, nil)
	res, err := uc.MyLearningStats(authedStatsCtx("user-1"))
	require.NoError(t, err)
	require.Equal(t, 10, repo.limit)
	require.Equal(t, want, res.StrugglingCards)
}

func TestStatsUsecase_MyLearningStats_TallyReviewsError(t *testing.T) {
	t.Parallel()
	sentinel := eris.New("boom")
	uc := NewStats(&fakeStatsFSRSRepo{totals: map[domain.CardgroupID]int{}}, &fakeStatsSwipeRepo{err: sentinel}, nil)

	res, err := uc.MyLearningStats(authedStatsCtx("user-1"))
	require.Error(t, err)
	assert.Nil(t, res)
	assert.True(t, errors.Is(err, sentinel))
	assert.Contains(t, err.Error(), "usecase: stats: tally reviews")
}

func TestStatsUsecase_MyLearningStats_OwnsAnyDeck_TrulyNew(t *testing.T) {
	t.Parallel()
	repo := &fakeStatsFSRSRepo{totals: map[domain.CardgroupID]int{}}
	uc := NewStats(repo, &fakeStatsSwipeRepo{}, nil)

	res, err := uc.MyLearningStats(authedStatsCtx("user-1"))
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.False(t, res.OwnsAnyDeck, "a user owning no cardgroup is not OwnsAnyDeck")
	assert.Empty(t, res.Decks)
}

func TestStatsUsecase_MyLearningStats_OwnsAnyDeck_EmptyDeck(t *testing.T) {
	t.Parallel()
	repo := &fakeStatsFSRSRepo{totals: map[domain.CardgroupID]int{"cg1": 0}}
	uc := NewStats(repo, &fakeStatsSwipeRepo{}, nil)

	res, err := uc.MyLearningStats(authedStatsCtx("user-1"))
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.True(t, res.OwnsAnyDeck, "owning an empty deck still counts as OwnsAnyDeck")
	assert.Empty(t, res.Decks, "an empty deck is omitted from Decks")
}

func TestStatsUsecase_MyLearningStats_OwnsAnyDeck_DeckWithCards(t *testing.T) {
	t.Parallel()
	repo := &fakeStatsFSRSRepo{
		tallies: []domain.MasteryTally{{CardgroupID: "cg1", Tier: domain.TierMature, Count: 1}},
		totals:  map[domain.CardgroupID]int{"cg1": 1},
	}
	uc := NewStats(repo, &fakeStatsSwipeRepo{}, nil)

	res, err := uc.MyLearningStats(authedStatsCtx("user-1"))
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.True(t, res.OwnsAnyDeck)
	require.Len(t, res.Decks, 1)
	assert.Equal(t, domain.CardgroupID("cg1"), res.Decks[0].CardgroupID)
}

func TestStatsUsecase_MyLearningStats_PropagatesCancelled(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		fsrs  fakeStatsFSRSRepo
		swipe fakeStatsSwipeRepo
	}{
		{name: "tally mastery", fsrs: fakeStatsFSRSRepo{masteryErr: context.Canceled}},
		{name: "list struggling cards", fsrs: fakeStatsFSRSRepo{strugglingErr: context.Canceled}},
		{name: "count cards by cardgroup", fsrs: fakeStatsFSRSRepo{totalsErr: context.Canceled}},
		{name: "tally reviews", swipe: fakeStatsSwipeRepo{err: context.Canceled}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := NewStats(&tt.fsrs, &tt.swipe, nil)
			_, err := uc.MyLearningStats(authedStatsCtx("user-1"))

			assertCancelled(t, err)
			require.Equal(t, context.Canceled, err, "expected unwrapped context.Canceled, got %v", err)
		})
	}
}
