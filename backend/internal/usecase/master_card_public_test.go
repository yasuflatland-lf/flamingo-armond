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
		ID:      id,
		Name:    domain.CardgroupName("Deck " + id),
		Status:  domain.MasterStatusPublished,
		Version: 1,
	}
}

func TestListPublicMasterCards_Unauthenticated(t *testing.T) {
	t.Parallel()
	uc := newMasterCardUC(t, &mockMasterCardReadRepo{}, &mockMasterCardgroupReadRepo{}, true)
	_, err := uc.ListPublicMasterCards(anonCtx(), MasterCardConnectionInput{MasterCardgroupID: "id-1"})
	assertUnauthenticated(t, err)
}

func TestListPublicMasterCards_DraftOrUnknownDeck_BadUserInput(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardReadRepo{}
	mcg := &mockMasterCardgroupReadRepo{
		findPublishedByIDFn: func(string) (*domain.MasterCardgroup, error) { return nil, repository.ErrNotFound },
	}
	uc := newMasterCardUC(t, mc, mcg, true)
	_, err := uc.ListPublicMasterCards(authedCtx("u1"), MasterCardConnectionInput{MasterCardgroupID: "missing"})
	assertValidationError(t, err, "masterCardgroupId", "master deck not found")
	if len(mc.findPageCalls) != 0 {
		t.Fatalf("page query must not run when the published gate rejects the deck, got %d calls", len(mc.findPageCalls))
	}
}

func TestListPublicMasterCards_FindPublishedByID_InfraError_Wrapped(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardReadRepo{}
	mcg := &mockMasterCardgroupReadRepo{
		findPublishedByIDFn: func(string) (*domain.MasterCardgroup, error) { return nil, eris.New("db down") },
	}
	uc := newMasterCardUC(t, mc, mcg, true)
	_, err := uc.ListPublicMasterCards(authedCtx("u1"), MasterCardConnectionInput{MasterCardgroupID: "id-1"})
	assertInternalChain(t, err, "usecase: master card: public list: find published by id")
	if len(mc.findPageCalls) != 0 {
		t.Fatalf("page query must not run when the published gate errors, got %d calls", len(mc.findPageCalls))
	}
}

func TestListPublicMasterCards_FindPublishedByID_ContextCancelled_PassesThrough(t *testing.T) {
	t.Parallel()
	mcg := &mockMasterCardgroupReadRepo{
		findPublishedByIDFn: func(string) (*domain.MasterCardgroup, error) { return nil, context.Canceled },
	}
	uc := newMasterCardUC(t, &mockMasterCardReadRepo{}, mcg, true)
	_, err := uc.ListPublicMasterCards(authedCtx("u1"), MasterCardConnectionInput{MasterCardgroupID: "id-1"})
	assertCancelled(t, err)
	require.Equal(t, context.Canceled, err, "expected unwrapped context.Canceled, got %v", err)
}

func TestListPublicMasterCards_Success(t *testing.T) {
	t.Parallel()
	rows := []*domain.MasterCard{
		masterCardFixture("a", "id-1", 1),
		masterCardFixture("b", "id-1", 2),
	}
	mc := &mockMasterCardReadRepo{findPageRows: rows, findPageTotal: 2}
	mcg := &mockMasterCardgroupReadRepo{
		findPublishedByIDFn: func(string) (*domain.MasterCardgroup, error) { return publishedMasterDeck("id-1"), nil },
	}
	uc := newMasterCardUC(t, mc, mcg, true)
	out, err := uc.ListPublicMasterCards(authedCtx("u1"), MasterCardConnectionInput{
		MasterCardgroupID: "id-1",
		First:             intPtr(10),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total := mustCountTotal(t, out.CountTotal); total != 2 {
		t.Fatalf("expected TotalCount 2, got %d", total)
	}
	if len(out.Items) != 2 {
		t.Fatalf("expected 2 cards, got %d", len(out.Items))
	}
	// Encoding here would double-encode cursors at the resolver boundary.
	if out.StartCur != "a" {
		t.Fatalf("StartCur: want raw id %q, got %q", "a", out.StartCur)
	}
	if out.EndCur != "b" {
		t.Fatalf("EndCur: want raw id %q, got %q", "b", out.EndCur)
	}
	if out.StartCur != out.Items[0].ID || out.EndCur != out.Items[1].ID {
		t.Fatalf("cursors must not be encoded; got StartCur=%q EndCur=%q", out.StartCur, out.EndCur)
	}
}

func TestListPublicMasterCards_AfterWithoutFirst(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardReadRepo{}
	mcg := &mockMasterCardgroupReadRepo{
		findPublishedByIDFn: func(string) (*domain.MasterCardgroup, error) { return publishedMasterDeck("id-1"), nil },
	}
	uc := newMasterCardUC(t, mc, mcg, false)
	after := idCursor("mc-1")
	_, err := uc.ListPublicMasterCards(authedCtx("u1"), MasterCardConnectionInput{
		MasterCardgroupID: "id-1",
		After:             after,
	})
	assertValidationError(t, err, "after", "after requires first")
	if len(mc.findPageCalls) != 0 || len(mc.findByIDCalls) != 0 {
		t.Fatalf("repository must not be touched: page=%d byID=%d", len(mc.findPageCalls), len(mc.findByIDCalls))
	}
}

func TestListPublicMasterCards_SearchNormalizesWhitespace(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardReadRepo{}
	mcg := &mockMasterCardgroupReadRepo{
		findPublishedByIDFn: func(string) (*domain.MasterCardgroup, error) { return publishedMasterDeck("id-1"), nil },
	}
	uc := newMasterCardUC(t, mc, mcg, true)
	blank := "   "
	_, err := uc.ListPublicMasterCards(authedCtx("u1"), MasterCardConnectionInput{
		MasterCardgroupID: "id-1",
		First:             intPtr(5),
		Search:            &blank,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if mc.findPageCalls[0].Search != nil {
		t.Fatalf("whitespace-only search must normalize to nil, got %q", *mc.findPageCalls[0].Search)
	}
}

func TestListPublicMasterCards_FindPage_RepoError_Wrapped(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardReadRepo{findPageErr: eris.New("db boom")}
	mcg := &mockMasterCardgroupReadRepo{
		findPublishedByIDFn: func(string) (*domain.MasterCardgroup, error) { return publishedMasterDeck("id-1"), nil },
	}
	uc := newMasterCardUC(t, mc, mcg, true)
	_, err := uc.ListPublicMasterCards(authedCtx("u1"), MasterCardConnectionInput{
		MasterCardgroupID: "id-1",
		First:             intPtr(5),
	})
	assertInternalChain(t, err, "usecase: master card: public list: find page")
}

func TestListPublicMasterCards_FindPage_PropagatesCancelled(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardReadRepo{findPageErr: context.Canceled}
	mcg := &mockMasterCardgroupReadRepo{
		findPublishedByIDFn: func(string) (*domain.MasterCardgroup, error) { return publishedMasterDeck("id-1"), nil },
	}
	uc := newMasterCardUC(t, mc, mcg, true)
	_, err := uc.ListPublicMasterCards(authedCtx("u1"), MasterCardConnectionInput{
		MasterCardgroupID: "id-1",
		First:             intPtr(5),
	})
	assertCancelled(t, err)
	require.Equal(t, context.Canceled, err, "expected unwrapped context.Canceled, got %v", err)
}

func TestListPublicMasterCards_CursorHydration_PropagatesCancelled(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardReadRepo{
		findByIDFn: func(string) (*domain.MasterCard, error) { return nil, context.Canceled },
	}
	mcg := &mockMasterCardgroupReadRepo{
		findPublishedByIDFn: func(string) (*domain.MasterCardgroup, error) { return publishedMasterDeck("id-1"), nil },
	}
	uc := newMasterCardUC(t, mc, mcg, true)
	after := idCursor("cur-1")
	_, err := uc.ListPublicMasterCards(authedCtx("u1"), MasterCardConnectionInput{
		MasterCardgroupID: "id-1",
		First:             intPtr(5),
		After:             after,
	})
	assertCancelled(t, err)
	require.Equal(t, context.Canceled, err, "expected unwrapped context.Canceled, got %v", err)
}
