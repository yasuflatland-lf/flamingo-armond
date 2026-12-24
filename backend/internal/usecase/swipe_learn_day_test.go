package usecase

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/domain/service"
)

// Inject the clock after construction to keep public constructor signatures unchanged.
func newSwipeLearnDayFixture(existing *domain.UserCardFSRS, now time.Time, logger *slog.Logger) (SwipeUsecase, *mockSwipeRecordRepoForSwipe) {
	byCardID := map[string]*domain.UserCardFSRS{}
	if existing != nil {
		byCardID[string(existing.CardID)] = existing
	}
	if logger == nil {
		logger = newTestLogger()
	}
	userFSRSRepo := &mockUserCardFSRSRepository{byCardID: byCardID}
	swipeRepo := &mockSwipeRecordRepoForSwipe{}
	tx := fakeTxRunner()
	uc := NewSwipeUsecase(
		tx,
		&mockCardRepository{
			findResult: &domain.Card{
				ID:          testCardID,
				CardgroupID: domain.CardgroupID(testCardgroupID),
			},
		},
		&mockCardgroupRepoForCard{
			findResult: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "user-1"},
		},
		swipeRepo,
		service.NewFSRSScheduler(),
		userFSRSRepo,
		logger,
	)
	uc.(*swipeUsecase).clock = fixedClock{now: now}
	return uc, swipeRepo
}

// Both guards apply to a same-day repeat, so only the log distinguishes which ran first.
func reviewedCardFSRS(lastReview time.Time) *domain.UserCardFSRS {
	return &domain.UserCardFSRS{
		UserID: domain.UserID("user-1"),
		CardID: testCardID,
		State: domain.FSRSState{
			Due:           lastReview.Add(24 * time.Hour),
			Stability:     12.5,
			Difficulty:    5.5,
			ScheduledDays: 1,
			Reps:          3,
			Lapses:        1,
			Phase:         domain.FSRSPhaseReview,
			LastReview:    lastReview,
		},
	}
}

func swipeCard1WithRating(uc SwipeUsecase, rating domain.Rating) (HandleSwipeOutcome, error) {
	return uc.HandleSwipe(authedCtx("user-1"), HandleSwipeInput{
		CardID:      testCardID,
		CardgroupID: testCardgroupID,
		Rating:      int(rating),
	})
}

// Success spares clients special handling for replayed requests.
func TestSwipeUsecase_HandleSwipe_SameLearnDayRepeat_IsSuccessShapedNoOp(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 6, 5, 3, 0, 0, 0, time.UTC)
	lastReview := domain.StartOfLearnDay(now).Add(time.Minute)
	existing := reviewedCardFSRS(lastReview)
	before := existing.State
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	uc, swipeRepo := newSwipeLearnDayFixture(existing, now, logger)

	outcome, err := uc.HandleSwipe(authedCtx("user-1"), HandleSwipeInput{CardID: strings.ToUpper(testCardID), CardgroupID: testCardgroupID, Rating: int(domain.RatingEasy)})

	require.NoError(t, err)
	require.Contains(t, buf.String(), `"msg":"swipe: repeat review ignored"`)
	require.NotContains(t, buf.String(), `"msg":"swipe: not-due review ignored"`)
	require.NotNil(t, outcome.Swipe, "an ignored repeat must still return the success variant")
	require.False(t, outcome.Swipe.Counted)
	require.Equal(t, testCardID, outcome.Swipe.CardID, "an ignored repeat still echoes the card id")
	require.Nil(t, outcome.Validation, "an ignored repeat is not a user-input error")
	require.Zero(t, swipeRepo.saveCalls)
	require.Nil(t, swipeRepo.schedule, "the FSRS row must not be re-upserted")
	require.Nil(t, swipeRepo.created, "no second swipe record may be written")
	require.Equal(t, before, existing.State, "the scheduling state must be left byte-identical")
	require.Equal(t, 3, existing.State.Reps)
	require.Equal(t, 1, existing.State.Lapses)
	require.InDelta(t, 12.5, existing.State.Stability, 0)
}

func TestSwipeUsecase_HandleSwipe_StaleTabNextMorning_NotDueIgnored(t *testing.T) {
	t.Parallel()

	day0 := time.Date(2026, 9, 28, 12, 0, 0, 0, time.UTC)
	uc0, repo0 := newSwipeLearnDayFixture(nil, day0, nil)
	outcome0, err := swipeCard1WithRating(uc0, domain.RatingHard)
	require.NoError(t, err)
	require.NotNil(t, outcome0.Swipe)
	require.True(t, outcome0.Swipe.Counted)
	existing := repo0.schedule
	require.NotNil(t, existing)
	require.True(t, existing.State.Due.Equal(time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)),
		"a first Hard must schedule the card two days out, got %s", existing.State.Due)
	before := existing.State

	day1 := time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	uc1, swipe1 := newSwipeLearnDayFixture(existing, day1, logger)

	outcome, err := swipeCard1WithRating(uc1, domain.RatingHard)

	require.NoError(t, err)
	require.NotNil(t, outcome.Swipe, "an ignored not-due rating must still return the success variant")
	require.False(t, outcome.Swipe.Counted)
	require.Nil(t, outcome.Validation, "an ignored not-due rating is not a user-input error")
	require.Zero(t, swipe1.saveCalls)
	require.Nil(t, swipe1.schedule, "a not-due rating must not upsert the FSRS row")
	require.Nil(t, swipe1.created, "a not-due rating must not write a swipe record")
	require.Equal(t, before, existing.State, "the scheduling state must be left byte-identical")
	require.Contains(t, buf.String(), `"msg":"swipe: not-due review ignored"`)
	require.Contains(t, buf.String(), `"card_id":"`+testCardID+`"`)
	require.Contains(t, buf.String(), `"due":"2026-09-30T12:00:00Z"`)
	require.Contains(t, buf.String(), `"learn_day_end":"2026-09-30T00:00:00Z"`)
	require.NotContains(t, buf.String(), `"msg":"swipe: repeat review ignored"`)
}
