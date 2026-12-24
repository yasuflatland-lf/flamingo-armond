package usecase

import (
	"context"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/google/uuid"
	"github.com/rotisserie/eris"
	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/domain/service"
)

func TestSwipeUsecase_HandleSwipe_StepFailures(t *testing.T) {
	// Run sequentially because the review step changes the global UUID random source.
	type repositories struct {
		card  *mockCardRepository
		state *mockUserCardFSRSRepository
		swipe *mockSwipeRecordRepoForSwipe
	}
	steps := []struct {
		name       string
		prefix     string
		inject     func(*testing.T, repositories, error)
		canCancel  bool
		beforeSave bool
	}{
		{
			name:       "lock",
			prefix:     "usecase: swipe: find card by id",
			inject:     func(_ *testing.T, repos repositories, err error) { repos.card.findErr = err },
			canCancel:  true,
			beforeSave: true,
		},
		{
			name:       "state read",
			prefix:     "usecase: swipe: find user-card fsrs",
			inject:     func(_ *testing.T, repos repositories, err error) { repos.state.findErr = err },
			canCancel:  true,
			beforeSave: true,
		},
		{
			name:   "review decision",
			prefix: "usecase: swipe: review card",
			inject: func(t *testing.T, _ repositories, err error) {
				uuid.SetRand(iotest.ErrReader(err))
				t.Cleanup(func() { uuid.SetRand(nil) })
			},
			beforeSave: true,
		},
		{
			name:      "save",
			prefix:    "usecase: swipe: save review",
			inject:    func(_ *testing.T, repos repositories, err error) { repos.swipe.saveErr = err },
			canCancel: true,
		},
	}
	failures := []struct {
		name string
		err  error
	}{
		{name: "failure", err: eris.New("simulated swipe step failure")},
		{name: "canceled", err: context.Canceled},
	}

	for _, step := range steps {
		for _, failure := range failures {
			if failure.err == context.Canceled && !step.canCancel {
				continue
			}
			t.Run(step.name+"/"+failure.name, func(t *testing.T) {
				repos := repositories{
					card:  &mockCardRepository{findResult: &domain.Card{ID: testCardID, CardgroupID: testCardgroupID}},
					state: &mockUserCardFSRSRepository{byCardID: map[string]*domain.UserCardFSRS{}},
					swipe: &mockSwipeRecordRepoForSwipe{},
				}
				step.inject(t, repos, failure.err)
				uc := NewSwipeUsecase(
					fakeTxRunner(),
					repos.card,
					&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: testCardgroupID, OwnerID: "user-1"}},
					repos.swipe,
					service.NewFSRSScheduler(),
					repos.state,
					newTestLogger(),
				)

				_, err := uc.HandleSwipe(authedCtx("user-1"), HandleSwipeInput{
					CardID:      testCardID,
					CardgroupID: testCardgroupID,
					Rating:      int(domain.RatingEasy),
				})

				if failure.err == context.Canceled {
					require.True(t, err == context.Canceled, "expected unwrapped context.Canceled, got %v", err)
				} else {
					assertInternalChain(t, err, step.prefix)
					require.ErrorIs(t, err, failure.err)
				}
				if step.beforeSave {
					require.Nil(t, repos.swipe.schedule)
					require.Nil(t, repos.swipe.created)
				}
			})
		}
	}
}

func TestHandleSwipe_MalformedCardgroupID_CardgroupNotFound(t *testing.T) {
	t.Parallel()
	forEachMalformedID(t, func(t *testing.T, id string) {
		tx, calls := dictTxRunner()
		cards := &mockCardRepository{}
		groups := &mockOwnershipFinder{result: &domain.Cardgroup{ID: testCardgroupID, OwnerID: "caller"}}
		uc := NewSwipeUsecase(tx, cards, groups, &mockSwipeRecordRepoForSwipe{}, nil, &mockUserCardFSRSRepository{}, newTestLogger())
		out, err := uc.HandleSwipe(authedCtx("caller"), HandleSwipeInput{CardID: testCardID, CardgroupID: id, Rating: int(domain.RatingEasy)})
		require.NoError(t, err)
		require.Equal(t, HandleSwipeOutcome{Validation: NewInputValidationInfo("cardgroupId", "cardgroup not found")}, out)
		require.Zero(t, *calls)
		require.Zero(t, *cards)
		require.Empty(t, groups.ids)
	})
}

func TestHandleSwipe_MalformedCardID_OwnedCardgroup_CardNotFound(t *testing.T) {
	t.Parallel()
	forEachMalformedID(t, func(t *testing.T, id string) {
		tx, calls := dictTxRunner()
		cards := &mockCardRepository{}
		groups := &mockOwnershipFinder{result: &domain.Cardgroup{ID: testCardgroupID, OwnerID: "caller"}}
		uc := NewSwipeUsecase(tx, cards, groups, &mockSwipeRecordRepoForSwipe{}, nil, &mockUserCardFSRSRepository{}, newTestLogger())
		out, err := uc.HandleSwipe(authedCtx("caller"), HandleSwipeInput{CardID: id, CardgroupID: testCardgroupID, Rating: int(domain.RatingEasy)})
		require.NoError(t, err)
		require.Equal(t, HandleSwipeOutcome{Validation: NewInputValidationInfo("cardId", "card not found")}, out)
		require.Zero(t, *calls)
		require.Zero(t, *cards)
		require.Equal(t, []domain.CardgroupID{testCardgroupID}, groups.ids)
	})
}

func TestHandleSwipe_UpperCaseIDs_ReachRepositoryLowerCased(t *testing.T) {
	t.Parallel()
	cards := &mockCardRepository{findResult: &domain.Card{ID: testCardID, CardgroupID: testCardgroupID}}
	uc := NewSwipeUsecase(fakeTxRunner(), cards, &mockOwnershipFinder{}, &mockSwipeRecordRepoForSwipe{}, nil, &mockUserCardFSRSRepository{}, newTestLogger())
	out, err := uc.HandleSwipe(authedCtx("caller"), HandleSwipeInput{
		CardID:      strings.ToUpper(testCardID),
		CardgroupID: strings.ToUpper(testCardgroupID),
		Rating:      int(domain.RatingEasy),
	})
	require.NoError(t, err)
	require.NotNil(t, out.Swipe)
	require.Equal(t, domain.CardID(testCardID), cards.lockedCardID)
	require.Equal(t, domain.CardgroupID(testCardgroupID), cards.lockedGroupID)
}
