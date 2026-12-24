package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/rotisserie/eris"
	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
)

type panicMasterCardRepo struct{}

func (panicMasterCardRepo) ListByMasterCardgroup(_ context.Context, _ domain.MasterCardgroupID) ([]*domain.MasterCard, error) {
	panic("not used in this test")
}

func (panicMasterCardRepo) ListByMasterCardgroupTx(_ context.Context, _ repository.Tx, _ domain.MasterCardgroupID) ([]*domain.MasterCard, error) {
	panic("not used in this test")
}

func (panicMasterCardRepo) FindByID(_ context.Context, _ domain.MasterCardID) (*domain.MasterCard, error) {
	panic("not used in this test")
}

func (panicMasterCardRepo) FindPageByMasterCardgroup(
	_ context.Context, _ domain.MasterCardgroupID, _ *repository.MasterCardCursor, _ int, _ *string,
) ([]*domain.MasterCard, error) {
	panic("not used in this test")
}

func (panicMasterCardRepo) CountByMasterCardgroup(ctx context.Context, masterCardgroupID domain.MasterCardgroupID, search *string) (int64, error) {
	panic("unexpected count")
}

func (panicMasterCardRepo) CreateTx(_ context.Context, _ repository.Tx, _ *domain.MasterCard) error {
	panic("not used in this test")
}

func (panicMasterCardRepo) UpsertManyTx(_ context.Context, _ repository.Tx, _ []*domain.MasterCard) (repository.UpsertManyTxResult, error) {
	panic("not used in this test")
}

func (panicMasterCardRepo) UpsertManyKeepPositionTx(_ context.Context, _ repository.Tx, _ []*domain.MasterCard) (repository.UpsertManyTxResult, error) {
	panic("not used in this test")
}

func (panicMasterCardRepo) ListFrontsByMasterCardgroupTx(_ context.Context, _ repository.Tx, _ domain.MasterCardgroupID) ([]string, error) {
	panic("not used in this test")
}

func (panicMasterCardRepo) DeleteByMasterCardgroupAndFrontsTx(_ context.Context, _ repository.Tx, _ domain.MasterCardgroupID, _ []string) (int64, error) {
	panic("not used in this test")
}

func (panicMasterCardRepo) DeleteTx(_ context.Context, _ repository.Tx, _ domain.MasterCardID) error {
	panic("not used in this test")
}

func (panicMasterCardRepo) FindByMasterCardgroupAndFront(_ context.Context, _ domain.MasterCardgroupID, _ string) (*domain.MasterCard, error) {
	panic("not used in this test")
}

func (panicMasterCardRepo) UpdateTx(_ context.Context, _ repository.Tx, _ domain.MasterCardID, _ repository.MasterCardUpdate) (*domain.MasterCard, error) {
	panic("not used in this test")
}

func (panicMasterCardRepo) DeleteManyTx(_ context.Context, _ repository.Tx, _ []domain.MasterCardID) (int64, error) {
	panic("not used in this test")
}

type findPageByMasterCardgroupCall struct {
	After  *repository.MasterCardCursor
	First  int
	Search *string
}

type mockMasterCardReadRepo struct {
	panicMasterCardRepo

	findPageRows  []*domain.MasterCard
	findPageTotal int64
	countGroup    string
	countSearch   *string
	findPageErr   error
	findPageCalls []findPageByMasterCardgroupCall

	findByIDFn    func(id domain.MasterCardID) (*domain.MasterCard, error)
	findByIDCalls []string
}

func (m *mockMasterCardReadRepo) FindPageByMasterCardgroup(
	_ context.Context,
	_ domain.MasterCardgroupID,
	after *repository.MasterCardCursor,
	first int,
	search *string,
) ([]*domain.MasterCard, error) {
	m.findPageCalls = append(m.findPageCalls, findPageByMasterCardgroupCall{
		After:  after,
		First:  first,
		Search: search,
	})
	if m.findPageErr != nil {
		return nil, m.findPageErr
	}
	return m.findPageRows, nil
}

func (m *mockMasterCardReadRepo) CountByMasterCardgroup(ctx context.Context, masterCardgroupID domain.MasterCardgroupID, search *string) (int64, error) {
	m.countGroup = string(masterCardgroupID)
	m.countSearch = search
	return m.findPageTotal, nil
}

func (m *mockMasterCardReadRepo) FindByID(_ context.Context, id domain.MasterCardID) (*domain.MasterCard, error) {
	m.findByIDCalls = append(m.findByIDCalls, string(id))
	if m.findByIDFn != nil {
		return m.findByIDFn(id)
	}
	return nil, repository.ErrNotFound
}

type mockMasterCardgroupReadRepo struct {
	findPublishedByIDFn func(id domain.MasterCardgroupID) (*domain.MasterCardgroup, error)
}

func (m *mockMasterCardgroupReadRepo) FindPublishedByID(_ context.Context, id domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
	if m.findPublishedByIDFn != nil {
		return m.findPublishedByIDFn(id)
	}
	return nil, repository.ErrNotFound
}

func masterCardFixture(id, mcgID string, pos int) *domain.MasterCard {
	now := time.Now().UTC()
	return &domain.MasterCard{
		ID:                domain.MasterCardID(id),
		MasterCardgroupID: domain.MasterCardgroupID(mcgID),
		CardFace: domain.CardFace{
			Front: domain.CardText("front-" + id),
			Back:  domain.CardText("back-" + id),
		},
		Position:  pos,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func newMasterCardUC(t *testing.T, mc repository.MasterCardRepository, mcg masterCardgroupRepoForMasterCard, isAdmin bool) MasterCardUsecase {
	t.Helper()
	return NewMasterCardUsecase(nil, mc, mcg, newTestAdminGate(isAdmin), newTestLogger())
}

func TestNewMasterCardUsecase_NilDepsPanic(t *testing.T) {
	t.Parallel()
	gate := newTestAdminGate(true)
	logger := newTestLogger()
	cases := map[string]func(){
		"nil masterCard": func() {
			NewMasterCardUsecase(nil, nil, &mockMasterCardgroupReadRepo{}, gate, logger)
		},
		"nil masterCardgroup": func() {
			NewMasterCardUsecase(nil, &mockMasterCardReadRepo{}, nil, gate, logger)
		},
		"nil adminGate": func() {
			NewMasterCardUsecase(nil, &mockMasterCardReadRepo{}, &mockMasterCardgroupReadRepo{}, nil, logger)
		},
		"nil logger": func() {
			NewMasterCardUsecase(nil, &mockMasterCardReadRepo{}, &mockMasterCardgroupReadRepo{}, gate, nil)
		},
	}
	for name, fn := range cases {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if r := recover(); r == nil {
					t.Fatalf("expected panic for %s", name)
				}
			}()
			fn()
		})
	}
}

func TestMasterCard_ListMasterCards_NonAdminForbidden(t *testing.T) {
	t.Parallel()
	uc := newMasterCardUC(t, &mockMasterCardReadRepo{}, &mockMasterCardgroupReadRepo{}, false)
	_, err := uc.ListMasterCards(authedCtx("u1"), MasterCardConnectionInput{MasterCardgroupID: masterTestDeckID})
	assertForbidden(t, err, "admin only")
}

func TestMasterCard_ListMasterCards_Unauthenticated(t *testing.T) {
	t.Parallel()
	uc := newMasterCardUC(t, &mockMasterCardReadRepo{}, &mockMasterCardgroupReadRepo{}, true)
	_, err := uc.ListMasterCards(anonCtx(), MasterCardConnectionInput{MasterCardgroupID: masterTestDeckID})
	assertUnauthenticated(t, err)
}

func TestMasterCard_ListMasterCards_DefaultPageSize(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardReadRepo{findPageTotal: 3, findPageRows: nil}
	uc := newMasterCardUC(t, mc, &mockMasterCardgroupReadRepo{}, true)
	_, err := uc.ListMasterCards(authedCtx("admin1"), MasterCardConnectionInput{MasterCardgroupID: masterTestDeckID})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(mc.findPageCalls) != 1 {
		t.Fatalf("expected 1 FindPage call, got %d", len(mc.findPageCalls))
	}
	if got := mc.findPageCalls[0].First; got != defaultPageSize+1 {
		t.Fatalf("expected First %d (default %d + 1 fetch), got %d", defaultPageSize+1, defaultPageSize, got)
	}
}

func TestMasterCard_ListMasterCards_PageSizeClampedToMax(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardReadRepo{}
	uc := newMasterCardUC(t, mc, &mockMasterCardgroupReadRepo{}, true)
	_, err := uc.ListMasterCards(authedCtx("admin1"), MasterCardConnectionInput{
		MasterCardgroupID: masterTestDeckID,
		First:             intPtr(1000),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := mc.findPageCalls[0].First; got != maxPageSize+1 {
		t.Fatalf("expected First clamped to %d (+1 fetch), got %d", maxPageSize+1, got)
	}
}

func TestMasterCard_ListMasterCards_AfterWithoutFirst(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardReadRepo{}
	uc := newMasterCardUC(t, mc, &mockMasterCardgroupReadRepo{}, true)
	after := idCursor(cursorIDA)
	_, err := uc.ListMasterCards(authedCtx("admin1"), MasterCardConnectionInput{
		MasterCardgroupID: masterTestDeckID,
		After:             after,
	})
	assertValidationError(t, err, "after", "after requires first")
	if len(mc.findPageCalls) != 0 || len(mc.findByIDCalls) != 0 {
		t.Fatalf("repository must not be touched: page=%d byID=%d", len(mc.findPageCalls), len(mc.findByIDCalls))
	}
}

func TestMasterCard_ListMasterCards_TotalCountOnly(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardReadRepo{findPageTotal: 17}
	uc := newMasterCardUC(t, mc, &mockMasterCardgroupReadRepo{}, true)
	out, err := uc.ListMasterCards(authedCtx("admin1"), MasterCardConnectionInput{
		MasterCardgroupID: masterTestDeckID,
		First:             intPtr(0),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total := mustCountTotal(t, out.CountTotal); total != 17 {
		t.Fatalf("expected TotalCount 17, got %d", total)
	}
	if len(out.Items) != 0 {
		t.Fatalf("expected no cards, got %d", len(out.Items))
	}
	if out.HasNext || out.HasPrev {
		t.Fatalf("expected no page flags, got hasNext=%v hasPrev=%v", out.HasNext, out.HasPrev)
	}
	if got := mc.findPageCalls[0].First; got != 0 {
		t.Fatalf("expected First 0, got %d", got)
	}
}

func TestMasterCard_ListMasterCards_ReturnsEdgesAndCursors(t *testing.T) {
	t.Parallel()
	rows := []*domain.MasterCard{
		masterCardFixture(cursorIDA, masterTestDeckID, 1),
		masterCardFixture(cursorIDB, masterTestDeckID, 2),
	}
	mc := &mockMasterCardReadRepo{findPageRows: rows, findPageTotal: 2}
	uc := newMasterCardUC(t, mc, &mockMasterCardgroupReadRepo{}, true)
	out, err := uc.ListMasterCards(authedCtx("admin1"), MasterCardConnectionInput{
		MasterCardgroupID: masterTestDeckID,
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
	// Encoding here would double-encode cursors in the resolver.
	if out.StartCur != cursorIDA {
		t.Fatalf("StartCur: want raw id %q, got %q", cursorIDA, out.StartCur)
	}
	if out.EndCur != cursorIDB {
		t.Fatalf("EndCur: want raw id %q, got %q", cursorIDB, out.EndCur)
	}
	if out.StartCur != string(out.Items[0].ID) || out.EndCur != string(out.Items[1].ID) {
		t.Fatalf("cursors must not be encoded; got StartCur=%q EndCur=%q", out.StartCur, out.EndCur)
	}
}

func TestMasterCard_ListMasterCards_SearchNormalizedToNil(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardReadRepo{}
	uc := newMasterCardUC(t, mc, &mockMasterCardgroupReadRepo{}, true)
	blank := "   "
	_, err := uc.ListMasterCards(authedCtx("admin1"), MasterCardConnectionInput{
		MasterCardgroupID: masterTestDeckID,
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

func TestMasterCard_ListMasterCards_SearchTrimmed(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardReadRepo{}
	uc := newMasterCardUC(t, mc, &mockMasterCardgroupReadRepo{}, true)
	raw := "  hello  "
	_, err := uc.ListMasterCards(authedCtx("admin1"), MasterCardConnectionInput{
		MasterCardgroupID: masterTestDeckID,
		First:             intPtr(5),
		Search:            &raw,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := mc.findPageCalls[0].Search
	if got == nil || *got != "hello" {
		t.Fatalf("search must be trimmed to %q, got %v", "hello", got)
	}
}

func TestMasterCard_ListMasterCards_RepoErrorWrapped(t *testing.T) {
	t.Parallel()
	sentinel := eris.New("db boom")
	mc := &mockMasterCardReadRepo{findPageErr: sentinel}
	uc := newMasterCardUC(t, mc, &mockMasterCardgroupReadRepo{}, true)
	_, err := uc.ListMasterCards(authedCtx("admin1"), MasterCardConnectionInput{
		MasterCardgroupID: masterTestDeckID,
		First:             intPtr(5),
	})
	assertInternalChain(t, err, "usecase: master card: list")
}

func TestMasterCard_ListMasterCards_SearchAwareTotalCount(t *testing.T) {
	t.Parallel()
	rows := []*domain.MasterCard{
		masterCardFixture(cursorIDA, masterTestDeckID, 0),
		masterCardFixture(cursorIDB, masterTestDeckID, 1),
	}
	mc := &mockMasterCardReadRepo{findPageRows: rows, findPageTotal: 2}
	uc := newMasterCardUC(t, mc, &mockMasterCardgroupReadRepo{}, true)
	search := "apple"
	out, err := uc.ListMasterCards(authedCtx("admin1"), MasterCardConnectionInput{
		MasterCardgroupID: masterTestDeckID,
		First:             intPtr(10),
		Search:            &search,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total := mustCountTotal(t, out.CountTotal); total != 2 {
		t.Fatalf("expected search-filtered TotalCount 2, got %d", total)
	}
	if mc.countGroup != masterTestDeckID || mc.countSearch == nil || *mc.countSearch != "apple" {
		t.Fatal("count must use the same deck and search as the page")
	}
	got := mc.findPageCalls[0].Search
	if got == nil || *got != "apple" {
		t.Fatalf("expected search %q to reach repo, got %v", "apple", got)
	}
}

func TestMasterCard_ListMasterCards_CursorHydratesPosition(t *testing.T) {
	t.Parallel()
	cursorCard := masterCardFixture(cursorIDA, masterTestDeckID, 7)
	mc := &mockMasterCardReadRepo{
		findByIDFn: func(domain.MasterCardID) (*domain.MasterCard, error) { return cursorCard, nil },
	}
	uc := newMasterCardUC(t, mc, &mockMasterCardgroupReadRepo{}, true)
	after := idCursor(cursorIDA)
	_, err := uc.ListMasterCards(authedCtx("admin1"), MasterCardConnectionInput{
		MasterCardgroupID: masterTestDeckID,
		First:             intPtr(5),
		After:             after,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	gotAfter := mc.findPageCalls[0].After
	if gotAfter == nil {
		t.Fatal("expected non-nil after cursor passed to repo")
	}
	if gotAfter.ID != cursorIDA {
		t.Fatalf("after cursor ID: want %q, got %q", cursorIDA, gotAfter.ID)
	}
	if gotAfter.Position == nil || *gotAfter.Position != 7 {
		t.Fatalf("after cursor must hydrate position 7, got %v", gotAfter.Position)
	}
}

func TestMasterCard_ListMasterCards_CursorCrossGroupRejected(t *testing.T) {
	t.Parallel()
	foreign := masterCardFixture(cursorForeignID, "other-group", 3)
	mc := &mockMasterCardReadRepo{
		findByIDFn: func(domain.MasterCardID) (*domain.MasterCard, error) { return foreign, nil },
	}
	uc := newMasterCardUC(t, mc, &mockMasterCardgroupReadRepo{}, true)
	after := idCursor(cursorForeignID)
	_, err := uc.ListMasterCards(authedCtx("admin1"), MasterCardConnectionInput{
		MasterCardgroupID: masterTestDeckID,
		First:             intPtr(5),
		After:             after,
	})
	assertValidationError(t, err, "after", "")
}

func TestMasterCard_ListMasterCards_CursorCorruptRejected(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardReadRepo{}
	uc := newMasterCardUC(t, mc, &mockMasterCardgroupReadRepo{}, true)
	after := &PageCursor{Malformed: true}
	_, err := uc.ListMasterCards(authedCtx("admin1"), MasterCardConnectionInput{
		MasterCardgroupID: masterTestDeckID,
		First:             intPtr(5),
		After:             after,
	})
	assertValidationError(t, err, "after", "invalid cursor")
	if len(mc.findByIDCalls) != 0 {
		t.Fatalf("corrupt cursor must be rejected before FindByID, got %d calls", len(mc.findByIDCalls))
	}
}

func TestMasterCard_ListMasterCards_CursorHydrationInfraErrorWrapped(t *testing.T) {
	t.Parallel()
	boom := eris.New("db down")
	mc := &mockMasterCardReadRepo{
		findByIDFn: func(domain.MasterCardID) (*domain.MasterCard, error) { return nil, boom },
	}
	uc := newMasterCardUC(t, mc, &mockMasterCardgroupReadRepo{}, true)
	after := idCursor(cursorIDB)
	_, err := uc.ListMasterCards(authedCtx("admin1"), MasterCardConnectionInput{
		MasterCardgroupID: masterTestDeckID,
		First:             intPtr(5),
		After:             after,
	})
	assertInternalChain(t, err, "usecase: master card: resolve cursor")
}

func TestMasterCard_ListMasterCards_FindPage_PropagatesCancelled(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardReadRepo{findPageErr: context.Canceled}
	uc := newMasterCardUC(t, mc, &mockMasterCardgroupReadRepo{}, true)
	_, err := uc.ListMasterCards(authedCtx("admin1"), MasterCardConnectionInput{
		MasterCardgroupID: masterTestDeckID,
		First:             intPtr(5),
	})

	assertCancelled(t, err)
	require.Equal(t, context.Canceled, err, "expected unwrapped context.Canceled, got %v", err)
}

func TestMasterCard_ListMasterCards_CursorHydration_PropagatesCancelled(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardReadRepo{
		findByIDFn: func(domain.MasterCardID) (*domain.MasterCard, error) { return nil, context.Canceled },
	}
	uc := newMasterCardUC(t, mc, &mockMasterCardgroupReadRepo{}, true)
	after := idCursor(cursorIDA)
	_, err := uc.ListMasterCards(authedCtx("admin1"), MasterCardConnectionInput{
		MasterCardgroupID: masterTestDeckID,
		First:             intPtr(5),
		After:             after,
	})

	assertCancelled(t, err)
	require.Equal(t, context.Canceled, err, "expected unwrapped context.Canceled, got %v", err)
}

func TestListMasterCards_MalformedDeckID_ValidationError(t *testing.T) {
	t.Parallel()
	for _, id := range malformedMasterIDs() {
		run, calls := dictTxRunner()
		finder := &fakePublishedMasterFinder{}
		uc := NewMasterCardUsecase(run, panicMasterCardRepo{}, finder, newTestAdminGate(true), newTestLogger())
		out, err := uc.ListMasterCards(authedCtx("admin1"), MasterCardConnectionInput{MasterCardgroupID: id})
		assertValidationError(t, err, "masterCardgroupId", "master deck not found")
		require.Zero(t, out)
		require.False(t, finder.called)
		require.Zero(t, *calls)
	}
}

func TestListPublicMasterCards_MalformedDeckID_DeckNotFound(t *testing.T) {
	t.Parallel()
	for _, id := range malformedMasterIDs() {
		run, calls := dictTxRunner()
		finder := &fakePublishedMasterFinder{}
		uc := NewMasterCardUsecase(run, panicMasterCardRepo{}, finder, newTestAdminGate(true), newTestLogger())
		out, err := uc.ListPublicMasterCards(authedCtx("admin1"), MasterCardConnectionInput{MasterCardgroupID: id})
		assertValidationError(t, err, "masterCardgroupId", "master deck not found")
		require.Zero(t, out)
		require.False(t, finder.called)
		require.Zero(t, *calls)
	}
}
