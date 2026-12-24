package usecase

import (
	"context"
	"testing"

	"github.com/rotisserie/eris"
	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
)

func publishedMasterDeck(id string) *domain.MasterCardgroup {
	return &domain.MasterCardgroup{
		ID:      domain.MasterCardgroupID(id),
		Name:    domain.CardgroupName("Deck " + id),
		Status:  domain.MasterStatusPublished,
		Version: 1,
	}
}

func TestListPublicMasterCards_Unauthenticated(t *testing.T) {
	t.Parallel()
	uc := newMasterCardUC(t, &mockMasterCardReadRepo{}, &mockMasterCardgroupReadRepo{}, true)
	_, err := uc.ListPublicMasterCards(anonCtx(), MasterCardConnectionInput{MasterCardgroupID: masterTestDeckID})
	assertUnauthenticated(t, err)
}

func TestListPublicMasterCards_DraftOrUnknownDeck_BadUserInput(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardReadRepo{}
	mcg := &mockMasterCardgroupReadRepo{
		findPublishedByIDFn: func(domain.MasterCardgroupID) (*domain.MasterCardgroup, error) { return nil, repository.ErrNotFound },
	}
	uc := newMasterCardUC(t, mc, mcg, true)
	_, err := uc.ListPublicMasterCards(authedCtx("u1"), MasterCardConnectionInput{MasterCardgroupID: masterTestDeckID})
	assertValidationError(t, err, "masterCardgroupId", "master deck not found")
	if len(mc.findPageCalls) != 0 {
		t.Fatalf("page query must not run when the published gate rejects the deck, got %d calls", len(mc.findPageCalls))
	}
}

func TestListPublicMasterCards_FindPublishedByID_InfraError_Wrapped(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardReadRepo{}
	mcg := &mockMasterCardgroupReadRepo{
		findPublishedByIDFn: func(domain.MasterCardgroupID) (*domain.MasterCardgroup, error) { return nil, eris.New("db down") },
	}
	uc := newMasterCardUC(t, mc, mcg, true)
	_, err := uc.ListPublicMasterCards(authedCtx("u1"), MasterCardConnectionInput{MasterCardgroupID: masterTestDeckID})
	assertInternalChain(t, err, "usecase: master card: public list: find published by id")
	if len(mc.findPageCalls) != 0 {
		t.Fatalf("page query must not run when the published gate errors, got %d calls", len(mc.findPageCalls))
	}
}

func TestListPublicMasterCards_FindPublishedByID_ContextCancelled_PassesThrough(t *testing.T) {
	t.Parallel()
	mcg := &mockMasterCardgroupReadRepo{
		findPublishedByIDFn: func(domain.MasterCardgroupID) (*domain.MasterCardgroup, error) { return nil, context.Canceled },
	}
	uc := newMasterCardUC(t, &mockMasterCardReadRepo{}, mcg, true)
	_, err := uc.ListPublicMasterCards(authedCtx("u1"), MasterCardConnectionInput{MasterCardgroupID: masterTestDeckID})
	assertCancelled(t, err)
	require.Equal(t, context.Canceled, err, "expected unwrapped context.Canceled, got %v", err)
}

func TestListPublicMasterCards_FindPage_RepoError_Wrapped(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardReadRepo{findPageErr: eris.New("db boom")}
	mcg := &mockMasterCardgroupReadRepo{
		findPublishedByIDFn: func(domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
			return publishedMasterDeck(masterTestDeckID), nil
		},
	}
	uc := newMasterCardUC(t, mc, mcg, true)
	_, err := uc.ListPublicMasterCards(authedCtx("u1"), MasterCardConnectionInput{
		MasterCardgroupID: masterTestDeckID,
		First:             intPtr(5),
	})
	assertInternalChain(t, err, "usecase: master card: public list: find page")
}
