package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/domain/service"
	"backend/internal/repository"
)

type recordingCardgroupRepoForSwipe struct {
	result *domain.Cardgroup
	gotID  string
}

func (r *recordingCardgroupRepoForSwipe) FindByID(_ context.Context, id string) (*domain.Cardgroup, error) {
	r.gotID = id
	return r.result, nil
}

type mockSwipeRecordRepoForSwipe struct {
	saveCalls int
	schedule  *domain.UserCardFSRS
	saveErr   error
	created   *domain.SwipeRecord
	// Snapshot both values at save time so later mutations cannot affect the assertions.
	phaseBeforeAtCreate domain.FSRSPhase

	stabilityBeforeAtCreate float64
}

func (m *mockSwipeRecordRepoForSwipe) SaveReviewTx(_ context.Context, _ repository.Tx, review domain.CardReview) error {
	m.saveCalls++
	sr := review.Record
	m.schedule = review.Schedule
	if m.saveErr != nil {
		return m.saveErr
	}
	m.created = sr
	if sr != nil {
		m.phaseBeforeAtCreate = sr.PhaseBefore
		m.stabilityBeforeAtCreate = sr.StabilityBefore
	}
	return nil
}

func TestSwipeUsecase_HandleSwipeCreatesUserFSRSStateForFirstSwipe(t *testing.T) {
	t.Parallel()

	cardRepo := &mockCardRepository{
		findResult: &domain.Card{
			ID:          "card-1",
			CardgroupID: domain.CardgroupID("cg-1"),
		},
	}
	cardgroupRepo := &mockCardgroupRepoForCard{
		findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "user-1"},
	}
	swipeRepo := &mockSwipeRecordRepoForSwipe{}
	userFSRSRepo := &mockUserCardFSRSRepository{byCardID: map[string]*domain.UserCardFSRS{}}
	tx := fakeTxRunner()
	uc := NewSwipeUsecase(
		tx,
		cardRepo,
		cardgroupRepo,
		swipeRepo,
		service.NewFSRSScheduler(),
		userFSRSRepo,
		newTestLogger(),
	)

	outcome, err := uc.HandleSwipe(authedCtx("user-1"), HandleSwipeInput{
		CardID:      "CARD-1",
		CardgroupID: "CG-1",
		Rating:      int(domain.RatingEasy),
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if outcome.Swipe == nil {
		t.Fatal("expected non-nil Swipe on success")
	}
	if outcome.Swipe.CardID != "card-1" {
		t.Fatalf("Swipe.CardID=%q, want card-1", outcome.Swipe.CardID)
	}
	require.True(t, outcome.Swipe.Counted)
	require.Zero(t, cardgroupRepo.findByIDCalls)
	if swipeRepo.schedule == nil {
		t.Fatal("expected per-user FSRS row to be upserted")
	}
	if swipeRepo.schedule.UserID != "user-1" || swipeRepo.schedule.CardID != "card-1" {
		t.Fatalf("unexpected upserted identity: %+v", swipeRepo.schedule)
	}
	if swipeRepo.schedule.State.Reps != 1 {
		t.Fatalf("expected first swipe to produce reps=1, got %+v", swipeRepo.schedule.State)
	}
	if swipeRepo.created == nil || swipeRepo.created.DifficultyAfter != swipeRepo.schedule.State.Difficulty {
		t.Fatalf("swipe DifficultyAfter must match the upserted user difficulty, swipe=%+v ucs=%+v", swipeRepo.created, swipeRepo.schedule)
	}
	if swipeRepo.created.CardgroupID != "cg-1" {
		t.Fatalf("created swipe cardgroup=%q, want cg-1", swipeRepo.created.CardgroupID)
	}
}

func TestSwipeUsecase_HandleSwipe_RecordsPreRatingPhase(t *testing.T) {
	t.Parallel()

	cardRepo := &mockCardRepository{
		findResult: &domain.Card{
			ID:          "card-1",
			CardgroupID: domain.CardgroupID("cg-1"),
		},
	}
	cardgroupRepo := &mockCardgroupRepoForCard{
		findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "user-1"},
	}
	swipeRepo := &mockSwipeRecordRepoForSwipe{}
	userFSRSRepo := &mockUserCardFSRSRepository{byCardID: map[string]*domain.UserCardFSRS{}}
	tx := fakeTxRunner()
	uc := NewSwipeUsecase(
		tx,
		cardRepo,
		cardgroupRepo,
		swipeRepo,
		service.NewFSRSScheduler(),
		userFSRSRepo,
		newTestLogger(),
	)

	outcome, err := uc.HandleSwipe(authedCtx("user-1"), HandleSwipeInput{
		CardID:      "card-1",
		CardgroupID: "cg-1",
		Rating:      int(domain.RatingEasy),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if outcome.Swipe == nil {
		t.Fatal("expected non-nil Swipe on success")
	}
	if swipeRepo.phaseBeforeAtCreate != domain.FSRSPhaseNew {
		t.Fatalf("PhaseBefore=%d, want FSRSPhaseNew (%d)", swipeRepo.phaseBeforeAtCreate, domain.FSRSPhaseNew)
	}
	if swipeRepo.schedule == nil || swipeRepo.schedule.State.Phase == domain.FSRSPhaseNew {
		t.Fatalf("upserted State.Phase must have advanced past FSRSPhaseNew, got %+v", swipeRepo.schedule)
	}
	if !swipeRepo.created.DueBefore.Equal(swipeRepo.created.ReviewedAt) {
		t.Fatalf("DueBefore=%v, want the new card's review instant %v", swipeRepo.created.DueBefore, swipeRepo.created.ReviewedAt)
	}
	wantStability := domain.NewFSRSStateForNewCard(time.Now().UTC()).Stability
	if swipeRepo.stabilityBeforeAtCreate != wantStability {
		t.Fatalf("StabilityBefore=%v, want %v", swipeRepo.stabilityBeforeAtCreate, wantStability)
	}
	if swipeRepo.schedule.State.Stability == wantStability {
		t.Fatalf("upserted State.Stability must have advanced past the new-card stability %v", wantStability)
	}
}

func TestSwipeUsecase_HandleSwipe_NonOwner_Validation(t *testing.T) {
	t.Parallel()

	cardgroupRepo := &mockCardgroupRepoForCard{
		findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "user-2"},
	}
	tx := fakeTxRunner()
	uc := NewSwipeUsecase(
		tx,
		&mockCardRepository{findErr: repository.ErrNotFound},
		cardgroupRepo,
		&mockSwipeRecordRepoForSwipe{},
		service.NewFSRSScheduler(),
		&mockUserCardFSRSRepository{byCardID: map[string]*domain.UserCardFSRS{}},
		newTestLogger(),
	)

	outcome, err := uc.HandleSwipe(authedCtx("user-1"), HandleSwipeInput{
		CardID:      "card-1",
		CardgroupID: "cg-1",
		Rating:      int(domain.RatingEasy),
	})

	require.NoError(t, err)
	require.NotNil(t, outcome.Validation)
	require.Equal(t, "cardgroupId", outcome.Validation.Field)
	require.Equal(t, "cardgroup not found", outcome.Validation.Message)
}

func TestSwipeUsecase_HandleSwipe_AnonymousRejectedBeforeRead(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		ctx  context.Context
	}{
		{"missing_user", anonCtx()},
		{"empty_sub", authedCtx("")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cards := &mockCardRepository{}
			groups := &mockCardgroupRepoForCard{}
			uc := NewSwipeUsecase(fakeTxRunner(), cards, groups, &mockSwipeRecordRepoForSwipe{},
				service.NewFSRSScheduler(), &mockUserCardFSRSRepository{}, newTestLogger())

			_, err := uc.HandleSwipe(tc.ctx, HandleSwipeInput{CardID: "card-1", CardgroupID: "cg-1", Rating: 99})
			assertUnauthenticated(t, err)
			require.Zero(t, groups.findByIDCalls)
			require.Zero(t, cards.findForUpdateCalls)
		})
	}
}

func TestSwipeUsecase_HandleSwipe_InvalidRating_ValidationVariant(t *testing.T) {
	t.Parallel()

	cardgroupRepo := &mockCardgroupRepoForCard{
		findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "user-1"},
	}
	tx := fakeTxRunner()
	uc := NewSwipeUsecase(
		tx,
		&mockCardRepository{},
		cardgroupRepo,
		&mockSwipeRecordRepoForSwipe{},
		service.NewFSRSScheduler(),
		&mockUserCardFSRSRepository{byCardID: map[string]*domain.UserCardFSRS{}},
		newTestLogger(),
	)

	outcome, err := uc.HandleSwipe(authedCtx("user-1"), HandleSwipeInput{
		CardID:      "card-1",
		CardgroupID: "cg-1",
		Rating:      9999,
	})

	if err != nil {
		t.Fatalf("expected nil error (validation goes to outcome), got: %v", err)
	}
	if outcome.Swipe != nil {
		t.Fatal("expected nil Swipe on validation failure")
	}
	if outcome.Validation == nil {
		t.Fatal("expected non-nil Validation on invalid rating")
	}
	if outcome.Validation.Field != "rating" {
		t.Fatalf("expected Validation.Field=%q, got %q", "rating", outcome.Validation.Field)
	}
}

func TestSwipeUsecase_HandleSwipe_CardNotFound_ValidationVariant(t *testing.T) {
	t.Parallel()

	cardRepo := &mockCardRepository{
		findErr: repository.ErrNotFound,
	}
	cardgroupRepo := &recordingCardgroupRepoForSwipe{
		result: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "user-1"},
	}
	swipeRepo := &mockSwipeRecordRepoForSwipe{}
	tx := fakeTxRunner()
	uc := NewSwipeUsecase(
		tx,
		cardRepo,
		cardgroupRepo,
		swipeRepo,
		service.NewFSRSScheduler(),
		&mockUserCardFSRSRepository{byCardID: map[string]*domain.UserCardFSRS{}},
		newTestLogger(),
	)

	outcome, err := uc.HandleSwipe(authedCtx("user-1"), HandleSwipeInput{
		CardID:      "card-missing",
		CardgroupID: "cg-1",
		Rating:      int(domain.RatingEasy),
	})

	if err != nil {
		t.Fatalf("expected nil error (validation goes to outcome), got: %v", err)
	}
	if outcome.Swipe != nil {
		t.Fatal("expected nil Swipe on validation failure")
	}
	if outcome.Validation == nil {
		t.Fatal("expected non-nil Validation on card-not-found")
	}
	if outcome.Validation.Field != "cardId" {
		t.Fatalf("expected Validation.Field=%q, got %q", "cardId", outcome.Validation.Field)
	}
	require.Equal(t, "cg-1", cardgroupRepo.gotID)
}

func TestSwipeUsecase_HandleSwipe_CardgroupNotFound_ValidationVariant(t *testing.T) {
	t.Parallel()

	cardgroupRepo := &mockCardgroupRepoForCard{
		findErr: repository.ErrNotFound,
	}
	tx := fakeTxRunner()
	uc := NewSwipeUsecase(
		tx,
		&mockCardRepository{findErr: repository.ErrNotFound},
		cardgroupRepo,
		&mockSwipeRecordRepoForSwipe{},
		service.NewFSRSScheduler(),
		&mockUserCardFSRSRepository{byCardID: map[string]*domain.UserCardFSRS{}},
		newTestLogger(),
	)

	outcome, err := uc.HandleSwipe(authedCtx("user-1"), HandleSwipeInput{
		CardID:      "card-1",
		CardgroupID: "cg-missing",
		Rating:      int(domain.RatingEasy),
	})

	if err != nil {
		t.Fatalf("expected nil error (validation goes to outcome), got: %v", err)
	}
	if outcome.Swipe != nil {
		t.Fatal("expected nil Swipe on validation failure")
	}
	if outcome.Validation == nil {
		t.Fatal("expected non-nil Validation on cardgroup-not-found")
	}
	if outcome.Validation.Field != "cardgroupId" {
		t.Fatalf("expected Validation.Field=%q, got %q", "cardgroupId", outcome.Validation.Field)
	}
	if outcome.Validation.Message != "cardgroup not found" {
		t.Fatalf("expected Validation.Message=%q, got %q", "cardgroup not found", outcome.Validation.Message)
	}
}

func TestSwipeUsecase_HandleSwipe_CardCrossCardgroup_ValidationVariant(t *testing.T) {
	t.Parallel()

	cardRepo := &mockCardRepository{findErr: repository.ErrNotFound}
	cardgroupRepo := &mockCardgroupRepoForCard{
		findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "user-1"},
	}
	tx := fakeTxRunner()
	uc := NewSwipeUsecase(
		tx,
		cardRepo,
		cardgroupRepo,
		&mockSwipeRecordRepoForSwipe{},
		service.NewFSRSScheduler(),
		&mockUserCardFSRSRepository{byCardID: map[string]*domain.UserCardFSRS{}},
		newTestLogger(),
	)

	outcome, err := uc.HandleSwipe(authedCtx("user-1"), HandleSwipeInput{
		CardID:      "card-1",
		CardgroupID: "cg-1",
		Rating:      int(domain.RatingEasy),
	})

	if err != nil {
		t.Fatalf("expected nil error (validation goes to outcome), got: %v", err)
	}
	if outcome.Swipe != nil {
		t.Fatal("expected nil Swipe on cross-cardgroup mismatch")
	}
	if outcome.Validation == nil {
		t.Fatal("expected non-nil Validation on cross-cardgroup mismatch")
	}
	if outcome.Validation.Field != "cardId" {
		t.Fatalf("expected Validation.Field=%q, got %q", "cardId", outcome.Validation.Field)
	}
	if outcome.Validation.Message != "card not found" {
		t.Fatalf("expected Validation.Message=%q, got %q", "card not found", outcome.Validation.Message)
	}
}
