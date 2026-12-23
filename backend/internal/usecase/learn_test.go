package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/domain/service"
	"backend/internal/repository"
)

type mockLearnCardRepo struct {
	rows []domain.DueCard
	err  error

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

func (m *mockLearnCardRepo) FindDueCardsForUser(_ context.Context, userID domain.UserID, cardgroupID domain.CardgroupID, window domain.LearnWindow, limit int) ([]domain.DueCard, error) {
	m.calls++
	m.userID = userID
	m.cardgroupID = cardgroupID
	m.window = window
	m.limit = limit
	return m.rows, m.err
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

func (m *mockLearnCardgroupRepo) FindByID(_ context.Context, _ string) (*domain.Cardgroup, error) {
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

func TestLearnUsecaseNextDueCards(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
	first := learnDueCard("repo-first", now.Add(-2*time.Hour), domain.FSRSPhaseReview)
	second := learnDueCard("repo-second", now.Add(-time.Hour), domain.FSRSPhaseReview)
	cardRepo := &mockLearnCardRepo{rows: []domain.DueCard{first, second}}
	uc := NewLearnUsecase(
		cardRepo,
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "u-1"}},
		notFoundPrefs(),
		service.NewOrderingPolicy(),
		20,
		100,
		fixedClock{now: now},
	)

	got, err := uc.NextDueCards(authedCtx("u-1"), "cg-1", learnIntPtr(5))

	require.NoError(t, err)
	require.Equal(t, 1, cardRepo.calls)
	require.Equal(t, domain.UserID("u-1"), cardRepo.userID)
	require.Equal(t, domain.CardgroupID("cg-1"), cardRepo.cardgroupID)
	require.Equal(t, now, cardRepo.window.Now)
	require.Equal(t, 5, cardRepo.limit)
	require.Equal(t, time.Date(2026, 5, 13, 0, 0, 0, 0, time.UTC), cardRepo.window.ReviewedBefore)
	require.Equal(t, time.Date(2026, 5, 14, 0, 0, 0, 0, time.UTC), cardRepo.window.DueBefore)
	require.Equal(t, []string{"repo-first", "repo-second"}, learnCardIDs(got))
}

func TestLearnUsecaseNextDueCardsAuthAndCardgroupErrors(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)

	t.Run("anonymous", func(t *testing.T) {
		t.Parallel()
		uc := NewLearnUsecase(
			&mockLearnCardRepo{},
			&mockLearnCardgroupRepo{},
			notFoundPrefs(),
			service.NewOrderingPolicy(),
			20,
			100,
			fixedClock{now: now},
		)
		_, err := uc.NextDueCards(anonCtx(), "cg-1", learnIntPtr(5))
		assertUnauthenticated(t, err)
	})

	t.Run("missing cardgroup", func(t *testing.T) {
		t.Parallel()
		uc := NewLearnUsecase(
			&mockLearnCardRepo{},
			&mockLearnCardgroupRepo{err: repository.ErrNotFound},
			notFoundPrefs(),
			service.NewOrderingPolicy(),
			20,
			100,
			fixedClock{now: now},
		)
		_, err := uc.NextDueCards(authedCtx("u-1"), "missing", learnIntPtr(5))
		assertValidationError(t, err, "cardgroupId", "")
	})

	t.Run("non owner", func(t *testing.T) {
		t.Parallel()
		uc := NewLearnUsecase(
			&mockLearnCardRepo{},
			&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "u-2"}},
			notFoundPrefs(),
			service.NewOrderingPolicy(),
			20,
			100,
			fixedClock{now: now},
		)
		_, err := uc.NextDueCards(authedCtx("u-1"), "cg-1", learnIntPtr(5))
		assertUnauthenticated(t, err)
	})
}

func TestLearnUsecaseNextDueCardsLimitClampAndEmpty(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		name      string
		in        *int
		wantLimit int
	}{
		{"nil uses default", nil, 20},
		{"zero uses default", learnIntPtr(0), 20},
		{"negative uses default", learnIntPtr(-1), 20},
		{"over max clamps", learnIntPtr(1000), 100},
		{"explicit passes through", learnIntPtr(5), 5},
		{"max passes through", learnIntPtr(100), 100},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cardRepo := &mockLearnCardRepo{rows: []domain.DueCard{}}
			uc := NewLearnUsecase(
				cardRepo,
				&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "u-1"}},
				notFoundPrefs(),
				service.NewOrderingPolicy(),
				20,
				100,
				fixedClock{now: now},
			)

			got, err := uc.NextDueCards(authedCtx("u-1"), "cg-1", tc.in)

			require.NoError(t, err)
			require.Empty(t, got)
			require.Equal(t, tc.wantLimit, cardRepo.limit)
			require.Equal(t, now, cardRepo.window.Now)
		})
	}
}

func TestLearnUsecaseNextDueCardsRepoError(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
	uc := NewLearnUsecase(
		&mockLearnCardRepo{err: errors.New("db down")},
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "u-1"}},
		notFoundPrefs(),
		service.NewOrderingPolicy(),
		20,
		100,
		fixedClock{now: now},
	)

	_, err := uc.NextDueCards(authedCtx("u-1"), "cg-1", learnIntPtr(5))

	assertInternalChain(t, err, "usecase: learn: find due cards")
}

func TestLearnUsecaseNextDueCardsCardgroupRepoInternalError(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
	uc := NewLearnUsecase(
		&mockLearnCardRepo{},
		&mockLearnCardgroupRepo{err: errors.New("db down")},
		notFoundPrefs(),
		service.NewOrderingPolicy(),
		20,
		100,
		fixedClock{now: now},
	)

	_, err := uc.NextDueCards(authedCtx("u-1"), "cg-1", learnIntPtr(5))

	assertInternalChain(t, err, "usecase: authorize cardgroup: find by id")
}

func TestNewLearnUsecase_PanicsOnInvalidDeps(t *testing.T) {
	t.Parallel()
	cardRepo := &mockLearnCardRepo{}
	cgRepo := &mockLearnCardgroupRepo{}
	t.Run("nil cardRepo", func(t *testing.T) {
		t.Parallel()
		require.Panics(t, func() {
			NewLearnUsecase(nil, cgRepo, notFoundPrefs(), nil, 20, 100, nil)
		})
	})
	t.Run("nil cardgroupRepo", func(t *testing.T) {
		t.Parallel()
		require.Panics(t, func() {
			NewLearnUsecase(cardRepo, nil, notFoundPrefs(), nil, 20, 100, nil)
		})
	})
	t.Run("nil userPrefs", func(t *testing.T) {
		t.Parallel()
		require.Panics(t, func() {
			NewLearnUsecase(cardRepo, cgRepo, nil, nil, 20, 100, nil)
		})
	})
	t.Run("defaultLimit greater than maxLimit", func(t *testing.T) {
		t.Parallel()
		require.Panics(t, func() {
			NewLearnUsecase(cardRepo, cgRepo, notFoundPrefs(), nil, 30, 20, nil)
		})
	})
}

func TestLearnUsecaseNextDueCards_TruncatesToDueLimit(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)

	rows := []domain.DueCard{
		learnDueCard("new-1", now.Add(-3*time.Hour), domain.FSRSPhaseNew),
		learnDueCard("new-2", now.Add(-2*time.Hour), domain.FSRSPhaseNew),
		learnDueCard("new-3", now.Add(-time.Hour), domain.FSRSPhaseNew),
		learnDueCard("rev-1", now.Add(-6*time.Hour), domain.FSRSPhaseReview),
		learnDueCard("rev-2", now.Add(-5*time.Hour), domain.FSRSPhaseReview),
		learnDueCard("rev-3", now.Add(-4*time.Hour), domain.FSRSPhaseReview),
	}
	cardRepo := &mockLearnCardRepo{rows: rows}
	uc := NewLearnUsecase(
		cardRepo,
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "u-1"}},
		notFoundPrefs(),
		service.NewOrderingPolicy(),
		20,
		100,
		fixedClock{now: now},
	)

	got, err := uc.NextDueCards(authedCtx("u-1"), "cg-1", learnIntPtr(3))

	require.NoError(t, err)
	require.Len(t, got, 3, "result must be truncated to the requested limit")
	require.Equal(t, []string{"rev-1", "rev-2", "new-1"}, learnCardIDs(got))
}

func TestLearnUsecaseNextDueCards_HappyPathReviewOnly(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
	rows := []domain.DueCard{
		learnDueCard("rev-1", now.Add(-5*time.Hour), domain.FSRSPhaseReview),
		learnDueCard("rev-2", now.Add(-4*time.Hour), domain.FSRSPhaseReview),
		learnDueCard("rev-3", now.Add(-3*time.Hour), domain.FSRSPhaseReview),
		learnDueCard("rev-4", now.Add(-2*time.Hour), domain.FSRSPhaseReview),
		learnDueCard("rev-5", now.Add(-time.Hour), domain.FSRSPhaseReview),
	}
	cardRepo := &mockLearnCardRepo{rows: rows}
	uc := NewLearnUsecase(
		cardRepo,
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "u-1"}},
		notFoundPrefs(),
		service.NewOrderingPolicy(),
		20,
		100,
		fixedClock{now: now},
	)

	got, err := uc.NextDueCards(authedCtx("u-1"), "cg-1", learnIntPtr(3))

	require.NoError(t, err)
	require.Len(t, got, 3, "result must contain exactly the requested limit")
	require.Equal(t, []string{"rev-1", "rev-2", "rev-3"}, learnCardIDs(got))
}

func ratioRows(now time.Time) []domain.DueCard {
	return []domain.DueCard{
		learnDueCard("new-1", now.Add(-3*time.Hour), domain.FSRSPhaseNew),
		learnDueCard("new-2", now.Add(-2*time.Hour), domain.FSRSPhaseNew),
		learnDueCard("new-3", now.Add(-time.Hour), domain.FSRSPhaseNew),
		learnDueCard("rev-1", now.Add(-6*time.Hour), domain.FSRSPhaseReview),
		learnDueCard("rev-2", now.Add(-5*time.Hour), domain.FSRSPhaseReview),
		learnDueCard("rev-3", now.Add(-4*time.Hour), domain.FSRSPhaseReview),
	}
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
	cardRepo := &mockLearnCardRepo{rows: ratioRows(now)}
	uc := NewLearnUsecase(
		cardRepo,
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "u-1"}},
		prefs,
		service.NewOrderingPolicy(),
		20,
		100,
		fixedClock{now: now},
	)

	got, err := uc.NextDueCards(authedCtx("u-1"), "cg-1", learnIntPtr(6))

	require.NoError(t, err)
	require.Equal(t, 1, prefs.calls, "the stored preference must be read once")
	require.Len(t, got, 6)
	require.Equal(t, []string{"rev-1", "new-1", "new-2", "rev-2", "new-3", "rev-3"}, learnCardIDs(got))
}

func TestLearnUsecaseNextDueCards_NoPreferenceUsesDefaultRatio(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
	cardRepo := &mockLearnCardRepo{rows: ratioRows(now)}
	uc := NewLearnUsecase(
		cardRepo,
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "u-1"}},
		notFoundPrefs(),
		service.NewOrderingPolicy(),
		20,
		100,
		fixedClock{now: now},
	)

	got, err := uc.NextDueCards(authedCtx("u-1"), "cg-1", learnIntPtr(6))

	require.NoError(t, err)
	require.Len(t, got, 6)
	require.Equal(t, []string{"rev-1", "rev-2", "new-1", "rev-3", "new-2", "new-3"}, learnCardIDs(got))
}

func newPracticeUsecase(cardRepo *mockLearnCardRepo, cgRepo *mockLearnCardgroupRepo, now time.Time) LearnUsecase {
	return NewLearnUsecase(
		cardRepo,
		cgRepo,
		notFoundPrefs(),
		service.NewOrderingPolicy(),
		20,
		100,
		fixedClock{now: now},
	)
}

func TestLearnUsecasePracticeTodaysCardsAuthAndCardgroupErrors(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)

	t.Run("anonymous", func(t *testing.T) {
		t.Parallel()
		uc := newPracticeUsecase(&mockLearnCardRepo{}, &mockLearnCardgroupRepo{}, now)
		_, err := uc.PracticeTodaysCards(anonCtx(), "cg-1", learnIntPtr(5))
		assertUnauthenticated(t, err)
	})

	t.Run("missing cardgroup", func(t *testing.T) {
		t.Parallel()
		uc := newPracticeUsecase(
			&mockLearnCardRepo{},
			&mockLearnCardgroupRepo{err: repository.ErrNotFound},
			now,
		)
		_, err := uc.PracticeTodaysCards(authedCtx("u-1"), "missing", learnIntPtr(5))
		assertValidationError(t, err, "cardgroupId", "")
	})

	t.Run("non owner", func(t *testing.T) {
		t.Parallel()
		uc := newPracticeUsecase(
			&mockLearnCardRepo{},
			&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "u-2"}},
			now,
		)
		_, err := uc.PracticeTodaysCards(authedCtx("u-1"), "cg-1", learnIntPtr(5))
		assertUnauthenticated(t, err)
	})

	t.Run("cardgroup repo infra error", func(t *testing.T) {
		t.Parallel()
		uc := newPracticeUsecase(
			&mockLearnCardRepo{},
			&mockLearnCardgroupRepo{err: errors.New("db down")},
			now,
		)
		_, err := uc.PracticeTodaysCards(authedCtx("u-1"), "cg-1", learnIntPtr(5))
		assertInternalChain(t, err, "usecase: authorize cardgroup: find by id")
	})
}

func TestLearnUsecasePracticeTodaysCardsCardRepoInfraError(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
	uc := newPracticeUsecase(
		&mockLearnCardRepo{practiceErr: errors.New("db down")},
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "u-1"}},
		now,
	)
	_, err := uc.PracticeTodaysCards(authedCtx("u-1"), "cg-1", learnIntPtr(5))
	assertInternalChain(t, err, "usecase: learn: find practice cards")
}

func TestLearnUsecasePracticeTodaysCards_PropagatesCancelled(t *testing.T) {
	t.Parallel()
	cardRepo := &mockLearnCardRepo{practiceErr: context.Canceled}
	uc := newPracticeUsecase(
		cardRepo,
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "u-1"}},
		time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC),
	)
	_, err := uc.PracticeTodaysCards(authedCtx("u-1"), "cg-1", nil)
	assertCancelled(t, err)
	require.Equal(t, context.Canceled, err, "expected unwrapped context.Canceled, got %v", err)
}

func TestLearnUsecasePracticeTodaysCardsLimitClamp(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		name      string
		in        *int
		wantLimit int
	}{
		// Practice treats the day's pool as a single unit.
		{"nil uses cap", nil, 100},
		{"zero uses cap", learnIntPtr(0), 100},
		{"over cap clamps", learnIntPtr(250), 100},
		{"explicit passes through", learnIntPtr(7), 7},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cardRepo := &mockLearnCardRepo{practiceRows: []domain.DueCard{}}
			uc := newPracticeUsecase(
				cardRepo,
				&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "u-1"}},
				now,
			)
			_, err := uc.PracticeTodaysCards(authedCtx("u-1"), "cg-1", tc.in)
			require.NoError(t, err)
			require.Equal(t, tc.wantLimit, cardRepo.practiceLimit)
		})
	}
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
				&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "u-1"}},
				tc.now,
			)
			_, err := uc.PracticeTodaysCards(authedCtx("u-1"), "cg-1", learnIntPtr(5))
			require.NoError(t, err)
			require.True(t, cardRepo.practiceReviewedAfter.Equal(tc.wantBoundary),
				"reviewedAfter: got %v, want instant %v", cardRepo.practiceReviewedAfter, tc.wantBoundary)
			require.Equal(t, domain.UserID("u-1"), cardRepo.practiceUserID)
			require.Equal(t, domain.CardgroupID("cg-1"), cardRepo.practiceCardgroupID)
		})
	}
}

func TestLearnUsecasePracticeTodaysCards_EmptyIsNonNilSlice(t *testing.T) {
	t.Parallel()

	cardRepo := &mockLearnCardRepo{practiceRows: []domain.DueCard{}}
	uc := newPracticeUsecase(
		cardRepo,
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "u-1"}},
		time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC),
	)
	got, err := uc.PracticeTodaysCards(authedCtx("u-1"), "cg-1", nil)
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
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "u-1"}},
		now,
	)
	got, err := uc.PracticeTodaysCards(authedCtx("u-1"), "cg-1", nil)
	require.NoError(t, err)
	require.Len(t, got, 3)
	for i, row := range rows {
		require.Same(t, row.Card, got[i].Card)
		require.Same(t, row.Schedule, got[i].Schedule)
	}
}

func learnDueCard(id string, due time.Time, state domain.FSRSPhase) domain.DueCard {
	return domain.DueCard{
		Card:     &domain.Card{ID: id},
		Schedule: &domain.UserCardFSRS{State: domain.FSRSState{Phase: state, Due: due}},
	}
}

func learnCardIDs(cards []domain.DueCard) []string {
	out := make([]string, len(cards))
	for i, card := range cards {
		out[i] = card.Card.ID
	}
	return out
}

func learnIntPtr(v int) *int { return &v }

func TestLearnUsecase_NextDueCards_FindCardgroup_PropagatesCancelled(t *testing.T) {
	t.Parallel()
	cgRepo := &mockLearnCardgroupRepo{err: context.Canceled}
	uc := NewLearnUsecase(
		&mockLearnCardRepo{},
		cgRepo,
		notFoundPrefs(),
		nil,
		20,
		100,
		fixedClock{now: time.Now()},
	)
	_, err := uc.NextDueCards(authedCtx("u-1"), "cg-1", nil)
	assertCancelled(t, err)
	require.Equal(t, context.Canceled, err, "expected unwrapped context.Canceled, got %v", err)
}

func TestLearnUsecase_NextDueCards_FindDueCards_PropagatesDeadlineExceeded(t *testing.T) {
	t.Parallel()
	cardRepo := &mockLearnCardRepo{err: context.DeadlineExceeded}
	cgRepo := &mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "u-1"}}
	uc := NewLearnUsecase(
		cardRepo,
		cgRepo,
		notFoundPrefs(),
		nil,
		20,
		100,
		fixedClock{now: time.Now()},
	)
	_, err := uc.NextDueCards(authedCtx("u-1"), "cg-1", nil)
	assertCancelled(t, err)
}

func TestLearnUsecaseNextDueCards_LoadUserPreferenceInternalError(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
	uc := NewLearnUsecase(
		&mockLearnCardRepo{},
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "u-1"}},
		&mockLearnUserPrefs{err: errors.New("db down")},
		service.NewOrderingPolicy(),
		20,
		100,
		fixedClock{now: now},
	)

	_, err := uc.NextDueCards(authedCtx("u-1"), "cg-1", learnIntPtr(5))

	assertInternalChain(t, err, "usecase: learn: load user preference")
}

func TestLearnUsecaseNextDueCards_LoadUserPreferencePropagatesCancelled(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
	uc := NewLearnUsecase(
		&mockLearnCardRepo{},
		&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "u-1"}},
		&mockLearnUserPrefs{err: context.Canceled},
		service.NewOrderingPolicy(),
		20,
		100,
		fixedClock{now: now},
	)

	_, err := uc.NextDueCards(authedCtx("u-1"), "cg-1", learnIntPtr(5))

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
			uc := NewLearnUsecase(
				cardRepo,
				&mockLearnCardgroupRepo{cardgroup: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "u-1"}},
				notFoundPrefs(),
				service.NewOrderingPolicy(),
				20,
				100,
				fixedClock{now: tc.now},
			)
			_, err := uc.NextDueCards(authedCtx("u-1"), "cg-1", learnIntPtr(5))
			require.NoError(t, err)
			require.True(t, cardRepo.window.ReviewedBefore.Equal(tc.want),
				"reviewedBefore: got %v, want instant %v", cardRepo.window.ReviewedBefore, tc.want)
		})
	}
}
