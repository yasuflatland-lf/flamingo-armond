package usecase

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"backend/internal/domain"
	"backend/internal/repository"
)

type mockLearnCardRepo struct {
	candidates domain.LearnQueueCandidates
	err        error

	cardgroupID domain.CardgroupID
	userID      domain.UserID
	window      domain.LearnWindow
	limit       int
	calls       int

	// Separate captures prevent one window from reading values recorded for the other.
	practiceRows          []domain.DueCard
	practiceErr           error
	practiceCardgroupID   domain.CardgroupID
	practiceUserID        domain.UserID
	practiceReviewedAfter time.Time
	practiceLimit         int
	practiceCalls         int
}

func (m *mockLearnCardRepo) FindDueCardsForUser(_ context.Context, userID domain.UserID, cardgroupID domain.CardgroupID, window domain.LearnWindow, limit int) (domain.LearnQueueCandidates, error) {
	m.calls++
	m.userID = userID
	m.cardgroupID = cardgroupID
	m.window = window
	m.limit = limit
	return m.candidates, m.err
}

func (m *mockLearnCardRepo) FindPracticeCardsForUser(_ context.Context, userID domain.UserID, cardgroupID domain.CardgroupID, reviewedAfter time.Time, limit int) ([]domain.DueCard, error) {
	m.practiceCalls++
	m.practiceUserID = userID
	m.practiceCardgroupID = cardgroupID
	m.practiceReviewedAfter = reviewedAfter
	m.practiceLimit = limit
	return m.practiceRows, m.practiceErr
}

type mockLearnCardgroupRepo struct {
	cardgroup *domain.Cardgroup
	err       error
}

func (m *mockLearnCardgroupRepo) FindByID(_ context.Context, _ domain.CardgroupID) (*domain.Cardgroup, error) {
	return m.cardgroup, m.err
}

type mockLearnUserPrefs struct {
	pref  *domain.UserPreference
	err   error
	calls int
}

func (m *mockLearnUserPrefs) Load(_ context.Context, _ string) (*domain.UserPreference, error) {
	m.calls++
	return m.pref, m.err
}

func notFoundPrefs() *mockLearnUserPrefs {
	return &mockLearnUserPrefs{}
}

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

func newLearnUsecaseAt(cardRepo CardRepoForLearn, cgRepo CardgroupRepoForLearn, prefs UserPrefsForLearn, now time.Time) LearnUsecase {
	uc := NewLearnUsecase(cardRepo, cgRepo, prefs)
	uc.(*learnUsecase).clock = fixedClock{now: now}
	return uc
}

func TestLearnUsecaseNextDueCards(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
	first := learnDueCard("repo-first", now.Add(-2*time.Hour), domain.FSRSPhaseReview)
	second := learnDueCard("repo-second", now.Add(-time.Hour), domain.FSRSPhaseReview)
	cardRepo := &mockLearnCardRepo{candidates: domain.LearnQueueCandidates{
		StrongestReviews: []domain.DueCard{first, second},
		WeakestReviews:   []domain.DueCard{second},
	}}
	uc := newLearnUsecaseAt(
		cardRepo,
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u-1"}},
		notFoundPrefs(),
		now,
	)

	got, err := uc.NextDueCards(authedCtx("u-1"), testCardgroupID, learnIntPtr(5))

	require.NoError(t, err)
	require.Equal(t, 1, cardRepo.calls)
	require.Equal(t, domain.UserID("u-1"), cardRepo.userID)
	require.Equal(t, domain.CardgroupID(testCardgroupID), cardRepo.cardgroupID)
	require.Equal(t, now, cardRepo.window.Now)
	require.Equal(t, 5, cardRepo.limit)
	require.Equal(t, time.Date(2026, 5, 13, 0, 0, 0, 0, time.UTC), cardRepo.window.ReviewedBefore)
	require.Equal(t, time.Date(2026, 5, 14, 0, 0, 0, 0, time.UTC), cardRepo.window.DueBefore)
	require.Equal(t, []string{"repo-second", "repo-first"}, learnCardIDs(got))
}

func TestLearnUsecaseNextDueCardsAuthAndCardgroupErrors(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)

	t.Run("anonymous", func(t *testing.T) {
		t.Parallel()
		uc := newLearnUsecaseAt(
			&mockLearnCardRepo{},
			&mockLearnCardgroupRepo{},
			notFoundPrefs(),
			now,
		)
		_, err := uc.NextDueCards(anonCtx(), testCardgroupID, learnIntPtr(5))
		assertUnauthenticated(t, err)
	})

	t.Run("missing cardgroup", func(t *testing.T) {
		t.Parallel()
		uc := newLearnUsecaseAt(
			&mockLearnCardRepo{},
			&mockLearnCardgroupRepo{err: repository.ErrNotFound},
			notFoundPrefs(),
			now,
		)
		_, err := uc.NextDueCards(authedCtx("u-1"), testCardgroupID, learnIntPtr(5))
		assertValidationError(t, err, "cardgroupId", "")
	})

	t.Run("non owner", func(t *testing.T) {
		t.Parallel()
		uc := newLearnUsecaseAt(
			&mockLearnCardRepo{},
			&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u-2"}},
			notFoundPrefs(),
			now,
		)
		_, err := uc.NextDueCards(authedCtx("u-1"), testCardgroupID, learnIntPtr(5))
		assertValidationError(t, err, "cardgroupId", "cardgroup not found")
	})
}

func TestLearnUsecase_Property_LimitClamp(t *testing.T) {
	t.Parallel()
	limits := rapid.OneOf(
		rapid.Just[*int](nil),
		rapid.Map(rapid.IntRange(-5, 0), learnIntPtr),
		rapid.Map(rapid.IntRange(1, 100), learnIntPtr),
		rapid.Map(rapid.IntRange(101, math.MaxInt32), learnIntPtr),
	)
	rapid.Check(t, func(t *rapid.T) {
		limit := limits.Draw(t, "limit")
		wantNext, wantPractice := 20, 100
		if limit != nil && *limit > 0 {
			wantNext = min(*limit, 100)
			wantPractice = wantNext
		}

		now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
		cardRepo := &mockLearnCardRepo{
			candidates: domain.LearnQueueCandidates{
				StrongestReviews: []domain.DueCard{},
				WeakestReviews:   []domain.DueCard{},
				NewCards:         []domain.DueCard{},
			},
			practiceRows: []domain.DueCard{},
		}
		uc := newLearnUsecaseAt(
			cardRepo,
			&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: testCardgroupID, OwnerID: "u-1"}},
			notFoundPrefs(),
			now,
		)
		ctx := authedCtx("u-1")
		got, err := uc.NextDueCards(ctx, testCardgroupID, limit)
		require.NoError(t, err)
		require.Empty(t, got)
		require.Equal(t, wantNext, cardRepo.limit)
		require.Equal(t, now, cardRepo.window.Now)

		_, err = uc.PracticeTodaysCards(ctx, testCardgroupID, limit)
		require.NoError(t, err)
		require.Equal(t, wantPractice, cardRepo.practiceLimit)
	})
}

func TestLearnUsecaseNextDueCardsRepoError(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
	uc := newLearnUsecaseAt(
		&mockLearnCardRepo{err: errors.New("db down")},
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u-1"}},
		notFoundPrefs(),
		now,
	)

	_, err := uc.NextDueCards(authedCtx("u-1"), testCardgroupID, learnIntPtr(5))

	assertInternalChain(t, err, "usecase: learn: find due cards")
}

func TestLearnUsecaseNextDueCardsCardgroupRepoInternalError(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
	uc := newLearnUsecaseAt(
		&mockLearnCardRepo{},
		&mockLearnCardgroupRepo{err: errors.New("db down")},
		notFoundPrefs(),
		now,
	)

	_, err := uc.NextDueCards(authedCtx("u-1"), testCardgroupID, learnIntPtr(5))

	assertInternalChain(t, err, "usecase: authorize cardgroup: find by id")
}

func TestNewLearnUsecase_PanicsOnInvalidDeps(t *testing.T) {
	t.Parallel()
	cardRepo := &mockLearnCardRepo{}
	cgRepo := &mockLearnCardgroupRepo{}
	t.Run("nil cardRepo", func(t *testing.T) {
		t.Parallel()
		require.Panics(t, func() {
			NewLearnUsecase(nil, cgRepo, notFoundPrefs())
		})
	})
	t.Run("nil cardgroupRepo", func(t *testing.T) {
		t.Parallel()
		require.Panics(t, func() {
			NewLearnUsecase(cardRepo, nil, notFoundPrefs())
		})
	})
	t.Run("nil userPrefs", func(t *testing.T) {
		t.Parallel()
		require.Panics(t, func() {
			NewLearnUsecase(cardRepo, cgRepo, nil)
		})
	})
}

func TestLearnUsecaseNextDueCards_TruncatesToDueLimit(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)

	cardRepo := &mockLearnCardRepo{candidates: ratioCandidates(now)}
	uc := newLearnUsecaseAt(
		cardRepo,
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u-1"}},
		notFoundPrefs(),
		now,
	)

	got, err := uc.NextDueCards(authedCtx("u-1"), testCardgroupID, learnIntPtr(3))

	require.NoError(t, err)
	require.Len(t, got, 3, "result must be truncated to the requested limit")
	require.Equal(t, []string{"rev-3", "rev-1", "new-1"}, learnCardIDs(got))
}

func TestLearnUsecaseNextDueCards_HappyPathReviewOnly(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
	cardRepo := &mockLearnCardRepo{candidates: domain.LearnQueueCandidates{
		StrongestReviews: []domain.DueCard{
			learnDueCard("rev-1", now.Add(-5*time.Hour), domain.FSRSPhaseReview),
			learnDueCard("rev-2", now.Add(-4*time.Hour), domain.FSRSPhaseReview),
			learnDueCard("rev-3", now.Add(-3*time.Hour), domain.FSRSPhaseReview),
		},
		WeakestReviews: []domain.DueCard{learnDueCard("rev-5", now.Add(-time.Hour), domain.FSRSPhaseReview)},
	}}
	uc := newLearnUsecaseAt(
		cardRepo,
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u-1"}},
		notFoundPrefs(),
		now,
	)

	got, err := uc.NextDueCards(authedCtx("u-1"), testCardgroupID, learnIntPtr(3))

	require.NoError(t, err)
	require.Len(t, got, 3, "result must contain exactly the requested limit")
	require.Equal(t, []string{"rev-5", "rev-1", "rev-2"}, learnCardIDs(got))
}

func ratioCandidates(now time.Time) domain.LearnQueueCandidates {
	rows := []domain.DueCard{
		learnDueCard("new-1", now.Add(-3*time.Hour), domain.FSRSPhaseNew),
		learnDueCard("new-2", now.Add(-2*time.Hour), domain.FSRSPhaseNew),
		learnDueCard("new-3", now.Add(-time.Hour), domain.FSRSPhaseNew),
		learnDueCard("rev-1", now.Add(-6*time.Hour), domain.FSRSPhaseReview),
		learnDueCard("rev-2", now.Add(-5*time.Hour), domain.FSRSPhaseReview),
		learnDueCard("rev-3", now.Add(-4*time.Hour), domain.FSRSPhaseReview),
	}
	return domain.LearnQueueCandidates{NewCards: rows[:3], StrongestReviews: rows[3:], WeakestReviews: rows[5:]}
}

func TestLearnUsecaseNextDueCards_UsesStoredRatio(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
	ratio, err := domain.ParseNewCardRatio(1, 2)
	require.NoError(t, err)
	prefs := &mockLearnUserPrefs{pref: &domain.UserPreference{
		UserID:       domain.UserID("u-1"),
		NewCardRatio: ratio,
	}}
	cardRepo := &mockLearnCardRepo{candidates: ratioCandidates(now)}
	uc := newLearnUsecaseAt(
		cardRepo,
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u-1"}},
		prefs,
		now,
	)

	got, err := uc.NextDueCards(authedCtx("u-1"), testCardgroupID, learnIntPtr(6))

	require.NoError(t, err)
	require.Equal(t, 1, prefs.calls, "the stored preference must be read once")
	require.Len(t, got, 6)
	require.Equal(t, []string{"rev-3", "new-1", "new-2", "rev-1", "new-3", "rev-2"}, learnCardIDs(got))
}

func TestLearnUsecaseNextDueCards_NoPreferenceUsesDefaultRatio(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
	cardRepo := &mockLearnCardRepo{candidates: ratioCandidates(now)}
	uc := newLearnUsecaseAt(
		cardRepo,
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u-1"}},
		notFoundPrefs(),
		now,
	)

	got, err := uc.NextDueCards(authedCtx("u-1"), testCardgroupID, learnIntPtr(6))

	require.NoError(t, err)
	require.Len(t, got, 6)
	require.Equal(t, []string{"rev-3", "rev-1", "new-1", "rev-2", "new-2", "new-3"}, learnCardIDs(got))
}

func newPracticeUsecase(cardRepo *mockLearnCardRepo, cgRepo *mockLearnCardgroupRepo, now time.Time) LearnUsecase {
	return newLearnUsecaseAt(cardRepo, cgRepo, notFoundPrefs(), now)
}

func TestLearnUsecasePracticeTodaysCardsAuthAndCardgroupErrors(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)

	t.Run("anonymous", func(t *testing.T) {
		t.Parallel()
		uc := newPracticeUsecase(&mockLearnCardRepo{}, &mockLearnCardgroupRepo{}, now)
		_, err := uc.PracticeTodaysCards(anonCtx(), testCardgroupID, learnIntPtr(5))
		assertUnauthenticated(t, err)
	})

	t.Run("missing cardgroup", func(t *testing.T) {
		t.Parallel()
		uc := newPracticeUsecase(
			&mockLearnCardRepo{},
			&mockLearnCardgroupRepo{err: repository.ErrNotFound},
			now,
		)
		_, err := uc.PracticeTodaysCards(authedCtx("u-1"), testCardgroupID, learnIntPtr(5))
		assertValidationError(t, err, "cardgroupId", "")
	})

	t.Run("non owner", func(t *testing.T) {
		t.Parallel()
		uc := newPracticeUsecase(
			&mockLearnCardRepo{},
			&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u-2"}},
			now,
		)
		_, err := uc.PracticeTodaysCards(authedCtx("u-1"), testCardgroupID, learnIntPtr(5))
		assertValidationError(t, err, "cardgroupId", "cardgroup not found")
	})

	t.Run("cardgroup repo infra error", func(t *testing.T) {
		t.Parallel()
		uc := newPracticeUsecase(
			&mockLearnCardRepo{},
			&mockLearnCardgroupRepo{err: errors.New("db down")},
			now,
		)
		_, err := uc.PracticeTodaysCards(authedCtx("u-1"), testCardgroupID, learnIntPtr(5))
		assertInternalChain(t, err, "usecase: authorize cardgroup: find by id")
	})
}

func TestLearnUsecasePracticeTodaysCardsCardRepoInfraError(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
	uc := newPracticeUsecase(
		&mockLearnCardRepo{practiceErr: errors.New("db down")},
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u-1"}},
		now,
	)
	_, err := uc.PracticeTodaysCards(authedCtx("u-1"), testCardgroupID, learnIntPtr(5))
	assertInternalChain(t, err, "usecase: learn: find practice cards")
}

func TestLearnUsecasePracticeTodaysCards_PropagatesCancelled(t *testing.T) {
	t.Parallel()
	cardRepo := &mockLearnCardRepo{practiceErr: context.Canceled}
	uc := newPracticeUsecase(
		cardRepo,
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u-1"}},
		time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC),
	)
	_, err := uc.PracticeTodaysCards(authedCtx("u-1"), testCardgroupID, nil)
	assertCancelled(t, err)
	require.Equal(t, context.Canceled, err, "expected unwrapped context.Canceled, got %v", err)
}

func TestLearnUsecasePracticeTodaysCards_PassesLearnDayStartAsReviewedAfter(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		now          time.Time
		wantBoundary time.Time
	}{
		{"evening UTC", time.Date(2026, 6, 6, 16, 30, 0, 0, time.UTC), time.Date(2026, 6, 6, 0, 0, 0, 0, time.UTC)},
		{"morning UTC", time.Date(2026, 6, 7, 3, 0, 0, 0, time.UTC), time.Date(2026, 6, 7, 0, 0, 0, 0, time.UTC)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cardRepo := &mockLearnCardRepo{}
			uc := newPracticeUsecase(
				cardRepo,
				&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u-1"}},
				tc.now,
			)
			_, err := uc.PracticeTodaysCards(authedCtx("u-1"), testCardgroupID, learnIntPtr(5))
			require.NoError(t, err)
			require.True(t, cardRepo.practiceReviewedAfter.Equal(tc.wantBoundary),
				"reviewedAfter: got %v, want instant %v", cardRepo.practiceReviewedAfter, tc.wantBoundary)
			require.Equal(t, domain.UserID("u-1"), cardRepo.practiceUserID)
			require.Equal(t, domain.CardgroupID(testCardgroupID), cardRepo.practiceCardgroupID)
		})
	}
}

func TestLearnUsecasePracticeTodaysCards_EmptyIsNonNilSlice(t *testing.T) {
	t.Parallel()

	cardRepo := &mockLearnCardRepo{practiceRows: nil}
	uc := newPracticeUsecase(
		cardRepo,
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u-1"}},
		time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC),
	)
	got, err := uc.PracticeTodaysCards(authedCtx("u-1"), testCardgroupID, nil)
	require.NoError(t, err)
	require.NotNil(t, got, "empty result must be a non-nil slice")
	require.Len(t, got, 0)
}

func TestLearnUsecasePracticeTodaysCards_PreservesRepoOrderAndPointers(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
	// This order makes an unintended OrderingPolicy pass visible.
	rows := []domain.DueCard{
		learnDueCard("p-1", now.Add(-time.Hour), domain.FSRSPhaseReview),
		learnDueCard("p-2", now.Add(-2*time.Hour), domain.FSRSPhaseNew),
		learnDueCard("p-3", now.Add(-3*time.Hour), domain.FSRSPhaseReview),
	}
	cardRepo := &mockLearnCardRepo{practiceRows: rows}
	uc := newPracticeUsecase(
		cardRepo,
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u-1"}},
		now,
	)
	got, err := uc.PracticeTodaysCards(authedCtx("u-1"), testCardgroupID, nil)
	require.NoError(t, err)
	require.Len(t, got, 3)
	for i, row := range rows {
		require.Same(t, row.Card, got[i].Card)
		require.Same(t, row.Schedule, got[i].Schedule)
	}
}

func learnDueCard(id string, due time.Time, state domain.FSRSPhase) domain.DueCard {
	return domain.DueCard{
		Card:     &domain.Card{ID: domain.CardID(id)},
		Schedule: &domain.UserCardFSRS{State: domain.FSRSState{Phase: state, Due: due}},
	}
}

func learnCardIDs(cards []domain.DueCard) []string {
	out := make([]string, len(cards))
	for i, card := range cards {
		out[i] = string(card.Card.ID)
	}
	return out
}

func learnIntPtr(v int) *int { return &v }

func TestLearnUsecase_NextDueCards_FindCardgroup_PropagatesCancelled(t *testing.T) {
	t.Parallel()
	cgRepo := &mockLearnCardgroupRepo{err: context.Canceled}
	uc := newLearnUsecaseAt(
		&mockLearnCardRepo{},
		cgRepo,
		notFoundPrefs(),
		time.Now(),
	)
	_, err := uc.NextDueCards(authedCtx("u-1"), testCardgroupID, nil)
	assertCancelled(t, err)
	require.Equal(t, context.Canceled, err, "expected unwrapped context.Canceled, got %v", err)
}

func TestLearnUsecase_NextDueCards_FindDueCards_PropagatesDeadlineExceeded(t *testing.T) {
	t.Parallel()
	cardRepo := &mockLearnCardRepo{err: context.DeadlineExceeded}
	cgRepo := &mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u-1"}}
	uc := newLearnUsecaseAt(
		cardRepo,
		cgRepo,
		notFoundPrefs(),
		time.Now(),
	)
	_, err := uc.NextDueCards(authedCtx("u-1"), testCardgroupID, nil)
	assertCancelled(t, err)
}

func TestLearnUsecaseNextDueCards_LoadUserPreferenceInternalError(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
	uc := newLearnUsecaseAt(
		&mockLearnCardRepo{},
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u-1"}},
		&mockLearnUserPrefs{err: errors.New("db down")},
		now,
	)

	_, err := uc.NextDueCards(authedCtx("u-1"), testCardgroupID, learnIntPtr(5))

	assertInternalChain(t, err, "usecase: learn: load user preference")
}

func TestLearnUsecaseNextDueCards_LoadUserPreferencePropagatesCancelled(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
	uc := newLearnUsecaseAt(
		&mockLearnCardRepo{},
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u-1"}},
		&mockLearnUserPrefs{err: context.Canceled},
		now,
	)

	_, err := uc.NextDueCards(authedCtx("u-1"), testCardgroupID, learnIntPtr(5))

	assertCancelled(t, err)
	require.Equal(t, context.Canceled, err, "expected unwrapped context.Canceled, got %v", err)
}

func TestLearnUsecaseNextDueCards_PassesUTCStartOfDayAsReviewedBefore(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{
			name: "before UTC midnight",
			now:  time.Date(2026, 6, 5, 23, 59, 0, 0, time.UTC),
			want: time.Date(2026, 6, 5, 0, 0, 0, 0, time.UTC),
		},
		{
			name: "after UTC midnight",
			now:  time.Date(2026, 6, 6, 0, 0, 0, 0, time.UTC),
			want: time.Date(2026, 6, 6, 0, 0, 0, 0, time.UTC),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cardRepo := &mockLearnCardRepo{}
			uc := newLearnUsecaseAt(
				cardRepo,
				&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u-1"}},
				notFoundPrefs(),
				tc.now,
			)
			_, err := uc.NextDueCards(authedCtx("u-1"), testCardgroupID, learnIntPtr(5))
			require.NoError(t, err)
			require.True(t, cardRepo.window.ReviewedBefore.Equal(tc.want),
				"reviewedBefore: got %v, want instant %v", cardRepo.window.ReviewedBefore, tc.want)
		})
	}
}

func TestLearn_NextDueCards_MalformedCardgroupID_CardgroupNotFound(t *testing.T) {
	t.Parallel()
	forEachMalformedID(t, func(t *testing.T, id string) {
		cards, groups, prefs := &mockLearnCardRepo{}, &mockOwnershipFinder{}, notFoundPrefs()
		uc := NewLearnUsecase(cards, groups, prefs)
		_, err := uc.NextDueCards(authedCtx("caller"), id, nil)
		assertValidationError(t, err, "cardgroupId", "cardgroup not found")
		require.Empty(t, groups.ids)
		require.Zero(t, cards.calls)
		require.Zero(t, cards.practiceCalls)
		require.Zero(t, prefs.calls)
	})
}

func TestLearn_PracticeTodaysCards_MalformedCardgroupID_CardgroupNotFound(t *testing.T) {
	t.Parallel()
	forEachMalformedID(t, func(t *testing.T, id string) {
		cards, groups, prefs := &mockLearnCardRepo{}, &mockOwnershipFinder{}, notFoundPrefs()
		uc := NewLearnUsecase(cards, groups, prefs)
		_, err := uc.PracticeTodaysCards(authedCtx("caller"), id, nil)
		assertValidationError(t, err, "cardgroupId", "cardgroup not found")
		require.Empty(t, groups.ids)
		require.Zero(t, cards.calls)
		require.Zero(t, cards.practiceCalls)
		require.Zero(t, prefs.calls)
	})
}
