package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"backend/internal/domain"
	"backend/internal/domain/service"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

type ownershipFixture struct {
	ctx          context.Context
	id           string
	cards        mockCardRepository
	groups       mockCardgroupRepository
	imports      mockDictCardRepo
	reviews      mockSwipeRecordRepoForSwipe
	destinations fakeUserCG
	merged       fakeUserCardRepo
}

func (f *ownershipFixture) card() CardUsecase {
	return NewCardUsecase(&f.cards, &f.groups, newTestLogger())
}

func (f *ownershipFixture) group() CardgroupUsecase {
	return NewCardgroupUsecase(nil, &f.groups, &mockAdminRoleTxReader{})
}

func (f *ownershipFixture) learn() LearnUsecase {
	return newLearnUsecaseAt(&mockLearnCardRepo{}, &f.groups, notFoundPrefs(), time.Time{})
}

func (f *ownershipFixture) catalog() MasterCatalogImportUsecase {
	masters := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterTestDeckID: {ID: masterTestDeckID}}}
	decks := NewMasterDeckUsecase(masters, &fakeMasterCardRepo{}, &f.merged, &f.destinations,
		&mockAdminRoleTxReader{}, stubTxRunner, newTestLogger())
	return NewMasterCatalogImportUsecase(masters, decks)
}

func (f *ownershipFixture) assertNoWrites(t *rapid.T) {
	t.Helper()
	require.Nil(t, f.cards.capturedCreate)
	require.Zero(t, f.cards.updateCalls)
	require.Empty(t, f.cards.deleteCalls)
	require.False(t, f.groups.updateCalled)
	require.False(t, f.groups.deleteCalled)
	require.Zero(t, f.imports.upsertCalls)
	require.Nil(t, f.reviews.created)
	require.Nil(t, f.reviews.schedule)
	require.Zero(t, f.merged.upsertCall)
	require.Empty(t, f.merged.writeEvents)
	require.Zero(t, f.destinations.createCalls)
	require.Zero(t, f.cards.deleteByIDsCalls)
	require.Nil(t, f.groups.capturedCreate)
}

func TestOwnership_ForeignCardgroupIsIndistinguishableFromMissing(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, field, message string
		call                 func(*ownershipFixture) (any, error)
	}{
		{"createCard", "cardgroupId", "cardgroup not found", func(f *ownershipFixture) (any, error) {
			return f.card().Create(f.ctx, CreateCardInput{CardgroupID: f.id, Front: "front", Back: "back"})
		}},
		{"cardsByCardgroupConnection", "cardgroupId", "cardgroup not found", func(f *ownershipFixture) (any, error) {
			return f.card().ListCardsByCardgroupConnection(f.ctx, CardConnectionInput{CardgroupID: f.id})
		}},
		{"importCards", "cardgroupId", "cardgroup not found", func(f *ownershipFixture) (any, error) {
			uc := NewCardImportUsecase(&f.groups, &f.imports, fakeTxRunner())
			return uc.Import(f.ctx, ImportCardsInput{CardgroupID: f.id, Payload: ImportText{Text: "front back\n"}})
		}},
		{"learnNextDueCards", "cardgroupId", "cardgroup not found", func(f *ownershipFixture) (any, error) {
			return f.learn().NextDueCards(f.ctx, f.id, nil)
		}},
		{"practiceTodaysCards", "cardgroupId", "cardgroup not found", func(f *ownershipFixture) (any, error) {
			return f.learn().PracticeTodaysCards(f.ctx, f.id, nil)
		}},
		{"mergeMasterCardgroup", "cardgroupId", "cardgroup not found", func(f *ownershipFixture) (any, error) {
			return f.catalog().MergeMaster(f.ctx, MergeMasterInput{MasterCardgroupID: masterTestDeckID, CardgroupID: f.id})
		}},
		{"mergeMasterCardgroupPreview", "cardgroupId", "cardgroup not found", func(f *ownershipFixture) (any, error) {
			return f.catalog().PreviewMergeMaster(f.ctx, MergeMasterInput{MasterCardgroupID: masterTestDeckID, CardgroupID: f.id})
		}},
		{"handleSwipe", "cardgroupId", "cardgroup not found", func(f *ownershipFixture) (any, error) {
			// The owner-scoped lock cannot see a card in a foreign deck.
			f.cards.findErr = repository.ErrNotFound
			uc := NewSwipeUsecase(fakeTxRunner(), &f.cards, &f.groups, &f.reviews,
				service.NewFSRSScheduler(), &mockUserCardFSRSRepository{}, newTestLogger())
			return uc.HandleSwipe(f.ctx, HandleSwipeInput{CardID: "card", CardgroupID: domain.CardgroupID(f.id), Rating: int(domain.RatingEasy)})
		}},
		{"updateCardgroup", "id", "cardgroup not found", func(f *ownershipFixture) (any, error) {
			return f.group().Update(f.ctx, f.id, UpdateCardgroupInput{Name: ptr("changed")})
		}},
		{"deleteCardgroup", "id", "cardgroup not found", func(f *ownershipFixture) (any, error) {
			return nil, f.group().Delete(f.ctx, f.id)
		}},
		{"updateCard", "id", "card not found", func(f *ownershipFixture) (any, error) {
			return f.card().Update(f.ctx, "card", UpdateCardInput{Front: ptr("changed")})
		}},
		{"deleteCard", "id", "card not found", func(f *ownershipFixture) (any, error) {
			return nil, f.card().Delete(f.ctx, "card")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rapid.Check(t, func(t *rapid.T) {
				ids := rapid.StringMatching(`[a-z0-9]{1,16}`)
				caller := ids.Draw(t, "caller")
				owner := ids.Filter(func(id string) bool { return id != caller }).Draw(t, "owner")
				deckIDs := ids
				if tc.name == "mergeMasterCardgroup" || tc.name == "mergeMasterCardgroupPreview" {
					deckIDs = rapid.StringMatching(`[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-8[0-9a-f]{3}-[0-9a-f]{12}`)
				}
				id := deckIDs.Draw(t, "deck")
				ctx := authedCtx(caller)
				type response struct {
					value          any
					field, message string
				}
				run := func(group *domain.Cardgroup, missingCard bool) response {
					f := &ownershipFixture{ctx: ctx, id: id}
					f.groups.findByIDFn = func(key string) (*domain.Cardgroup, error) {
						require.Equal(t, id, key)
						return f.destinations.FindByID(ctx, domain.CardgroupID(key))
					}
					if group != nil {
						f.destinations.byID = map[string]*domain.Cardgroup{id: group}
					}
					if missingCard {
						f.cards.findErr = repository.ErrNotFound
					} else {
						f.cards.findResult = &domain.Card{ID: "card", CardgroupID: domain.CardgroupID(id)}
					}

					out, err := tc.call(f)
					require.NotErrorIs(t, err, ucerr.ErrUnauthenticated)
					f.assertNoWrites(t)
					if missingCard {
						require.Equal(t, 1, f.cards.findByIDCalls)
						require.Zero(t, f.destinations.findByIDCalls)
					} else {
						require.Equal(t, 1, f.destinations.findByIDCalls)
					}

					want := NewInputValidationInfo(tc.field, tc.message)
					switch out.(type) {
					case UpdateCardOutcome:
						require.NoError(t, err)
						require.Equal(t, UpdateCardOutcome{Validation: want}, out)
					case UpdateCardgroupOutcome:
						require.NoError(t, err)
						require.Equal(t, UpdateCardgroupOutcome{Validation: want}, out)
					case HandleSwipeOutcome:
						require.NoError(t, err)
						require.Equal(t, HandleSwipeOutcome{Validation: want}, out)
					default:
						var ve *ucerr.ValidationError
						require.ErrorAs(t, err, &ve)
						require.Equal(t, tc.field, ve.Field)
						require.Equal(t, tc.message, ve.Message)
						return response{out, ve.Field, ve.Message}
					}
					return response{value: out}
				}
				missing := run(nil, false)
				foreign := run(&domain.Cardgroup{ID: domain.CardgroupID(id), OwnerID: domain.UserID(owner)}, false)
				require.Equal(t, missing, foreign)
				if tc.name == "updateCard" || tc.name == "deleteCard" {
					require.Equal(t, foreign, run(nil, true))
				}
			})
		})
	}
}
