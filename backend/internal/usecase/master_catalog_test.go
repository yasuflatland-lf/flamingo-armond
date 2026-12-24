package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rotisserie/eris"
	"github.com/stretchr/testify/require"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

type mockMasterCatalogRepository struct {
	deckReadCalls  int
	findPageResult []*repository.MasterCatalogItem
	findPageTotal  int64
	countSearch    *string
	countCalls     int
	findPageErr    error
	findPageCalls  []findPublishedPageCall

	findByIDFn          func(id domain.MasterCardgroupID) (*domain.MasterCardgroup, error)
	findPublishedByIDFn func(id domain.MasterCardgroupID) (*domain.MasterCardgroup, error)

	findPageAnyStatus      []*repository.MasterCatalogItem
	findPageAnyStatusTotal int64
	findAdminErr           error
	findAdminCalls         []findPublishedPageCall
	countCardsRes          int64
	countCardsErr          error
	txs                    []repository.Tx
	operations             []string
	createCalls            []*domain.MasterCardgroup
	createErr              error
	updateFn               func(id domain.MasterCardgroupID, patch repository.MasterCardgroupUpdate) (*domain.MasterCardgroup, error)
	deleteErr              error
	findByIDForUpdateTxFn  func(tx repository.Tx, id domain.MasterCardgroupID) (*domain.MasterCardgroup, error)
	countCardsTxFn         func(tx repository.Tx, id domain.MasterCardgroupID) (int64, error)
	saveLifecycleTxFn      func(tx repository.Tx, m *domain.MasterCardgroup) (*domain.MasterCardgroup, error)
}

type findPublishedPageCall struct {
	After  *repository.MasterCatalogCursor
	First  int
	Search *string
}

func (m *mockMasterCatalogRepository) FindPublishedPage(
	_ context.Context,
	after *repository.MasterCatalogCursor,
	first int,
	search *string,
) ([]*repository.MasterCatalogItem, error) {
	m.findPageCalls = append(m.findPageCalls, findPublishedPageCall{
		After: after, First: first, Search: search,
	})
	if m.findPageErr != nil {
		return nil, m.findPageErr
	}
	return m.findPageResult, nil
}

func (m *mockMasterCatalogRepository) CountPublished(ctx context.Context, search *string) (int64, error) {
	m.countSearch = search
	m.countCalls++
	return m.findPageTotal, nil
}

func (m *mockMasterCatalogRepository) FindPublishedByID(_ context.Context, id domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
	m.deckReadCalls++
	if m.findPublishedByIDFn != nil {
		return m.findPublishedByIDFn(id)
	}
	return nil, repository.ErrNotFound
}

func (m *mockMasterCatalogRepository) FindByID(_ context.Context, id domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
	m.deckReadCalls++
	if m.findByIDFn != nil {
		return m.findByIDFn(id)
	}
	return nil, repository.ErrNotFound
}

func (m *mockMasterCatalogRepository) FindPageAnyStatus(
	_ context.Context,
	after *repository.MasterCatalogCursor,
	first int,
	search *string,
) ([]*repository.MasterCatalogItem, error) {
	m.findAdminCalls = append(m.findAdminCalls, findPublishedPageCall{
		After: after, First: first, Search: search,
	})
	if m.findAdminErr != nil {
		return nil, m.findAdminErr
	}
	return m.findPageAnyStatus, nil
}

func (m *mockMasterCatalogRepository) CountAnyStatus(ctx context.Context, search *string) (int64, error) {
	m.countSearch = search
	m.countCalls++
	return m.findPageAnyStatusTotal, nil
}

func (m *mockMasterCatalogRepository) CountCards(_ context.Context, _ domain.MasterCardgroupID) (int64, error) {
	m.deckReadCalls++
	return m.countCardsRes, m.countCardsErr
}

func (m *mockMasterCatalogRepository) CreateTx(_ context.Context, tx repository.Tx, mc *domain.MasterCardgroup) error {
	m.txs = append(m.txs, tx)
	m.operations = append(m.operations, "CreateTx")

	if m.createErr != nil {
		return m.createErr
	}
	m.createCalls = append(m.createCalls, mc)
	return nil
}

func (m *mockMasterCatalogRepository) UpdateTx(_ context.Context, tx repository.Tx, id domain.MasterCardgroupID, patch repository.MasterCardgroupUpdate) (*domain.MasterCardgroup, error) {
	m.txs = append(m.txs, tx)
	m.operations = append(m.operations, "UpdateTx")

	if m.updateFn != nil {
		return m.updateFn(id, patch)
	}
	return nil, repository.ErrNotFound
}

func (m *mockMasterCatalogRepository) DeleteTx(_ context.Context, tx repository.Tx, _ domain.MasterCardgroupID) error {
	m.txs = append(m.txs, tx)
	m.operations = append(m.operations, "DeleteTx")
	return m.deleteErr
}

func (m *mockMasterCatalogRepository) FindByIDForUpdateTx(_ context.Context, tx repository.Tx, id domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
	m.txs = append(m.txs, tx)
	m.operations = append(m.operations, "FindByIDForUpdateTx")

	if m.findByIDForUpdateTxFn != nil {
		return m.findByIDForUpdateTxFn(tx, id)
	}
	return nil, repository.ErrNotFound
}

func (m *mockMasterCatalogRepository) CountCardsTx(_ context.Context, tx repository.Tx, id domain.MasterCardgroupID) (int64, error) {
	m.txs = append(m.txs, tx)
	m.operations = append(m.operations, "CountCardsTx")

	return m.countCardsTxFn(tx, id)
}

func (m *mockMasterCatalogRepository) SaveLifecycleTx(_ context.Context, tx repository.Tx, master *domain.MasterCardgroup) (*domain.MasterCardgroup, error) {
	m.txs = append(m.txs, tx)
	m.operations = append(m.operations, "SaveLifecycleTx")

	return m.saveLifecycleTxFn(tx, master)
}

func catalogItem(id string, cardCount int64) *repository.MasterCatalogItem {
	now := time.Now().UTC()
	return &repository.MasterCatalogItem{
		Cardgroup: &domain.MasterCardgroup{
			ID:        domain.MasterCardgroupID(id),
			Name:      domain.CardgroupName("Deck " + id),
			Status:    domain.MasterStatusPublished,
			Version:   1,
			CreatedAt: now,
			UpdatedAt: now,
		},
		CardCount: cardCount,
	}
}

type masterCatalogUsecasesForTest struct {
	MasterCatalogUsecase
	MasterCatalogImportUsecase
	MasterCatalogAdminUsecase
}

func newMasterCatalogUsecasesForTest(tx repository.TxRunner, repo *mockMasterCatalogRepository, deckUC masterDeckUsecaseFacade, adminGate *AdminGate) masterCatalogUsecasesForTest {
	return masterCatalogUsecasesForTest{
		MasterCatalogUsecase:       NewMasterCatalogUsecase(repo),
		MasterCatalogImportUsecase: NewMasterCatalogImportUsecase(repo, deckUC),
		MasterCatalogAdminUsecase:  NewMasterCatalogAdminUsecase(tx, repo, adminGate),
	}
}

func TestNewMasterCatalogUsecase_PanicsOnNilRepo(t *testing.T) {
	require.Panics(t, func() { NewMasterCatalogUsecase(nil) })
}

func TestNewMasterCatalogImportUsecase_PanicsOnNilDeps(t *testing.T) {
	require.Panics(t, func() { NewMasterCatalogImportUsecase(nil, &mockCopyMasterToUserUC{}) })
	require.Panics(t, func() { NewMasterCatalogImportUsecase(&mockMasterCatalogRepository{}, nil) })
}

func TestNewMasterCatalogAdminUsecase_PanicsOnNilDeps(t *testing.T) {
	t.Parallel()
	require.Panics(t, func() { NewMasterCatalogAdminUsecase(nil, nil, newTestAdminGate(true)) })
	require.Panics(t, func() { NewMasterCatalogAdminUsecase(nil, &mockMasterCatalogRepository{}, nil) })
}

func TestListPublishedConnection_Unauthenticated(t *testing.T) {
	uc := newMasterCatalogUsecasesForTest(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(true))

	_, err := uc.ListPublishedConnection(context.Background(), MasterCatalogConnectionInput{})
	if !errors.Is(err, ucerr.ErrUnauthenticated) {
		t.Fatalf("want ErrUnauthenticated, got %v", err)
	}
}

func TestListPublishedConnection_Forward_TrimsExtraRow_SetsHasNext(t *testing.T) {
	repo := &mockMasterCatalogRepository{
		findPageTotal: 5,
		findPageResult: []*repository.MasterCatalogItem{
			catalogItem(cursorIDA, 10), catalogItem(cursorIDB, 20), catalogItem(cursorIDC, 30),
		},
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))

	out, err := uc.ListPublishedConnection(authedCtx("u1"), MasterCatalogConnectionInput{
		First: intPtr(2),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(out.Items) != 2 {
		t.Fatalf("want 2 items after trim, got %d", len(out.Items))
	}
	if !out.HasNext {
		t.Fatal("want HasNext=true")
	}
	if out.HasPrev {
		t.Fatal("want HasPrev=false (no after cursor)")
	}
	if total := mustCountTotal(t, out.CountTotal); total != 5 {
		t.Fatalf("want TotalCount=5, got %d", total)
	}
	if out.StartCur != cursorIDA || out.EndCur != cursorIDB {
		t.Fatalf("want start=%s end=%s, got start=%s end=%s", cursorIDA, cursorIDB, out.StartCur, out.EndCur)
	}
	if out.Items[0].CardCount != 10 {
		t.Fatalf("want cardCount 10 preserved, got %d", out.Items[0].CardCount)
	}

	if len(repo.findPageCalls) != 1 {
		t.Fatalf("want 1 FindPublishedPage call, got %d", len(repo.findPageCalls))
	}
	call := repo.findPageCalls[0]
	if call.First != 3 {
		t.Fatalf("want repo first=3 (+1 trick), got %d", call.First)
	}
	if want := (PageOrdering{OrderBy: "sort_order", Direction: "ASC"}); out.Ordering != want {
		t.Fatalf("want ordering %+v, got %+v", want, out.Ordering)
	}
}

func TestListPublishedConnection_Forward_NoExtraRow_NoNextPage(t *testing.T) {
	repo := &mockMasterCatalogRepository{
		findPageTotal:  2,
		findPageResult: []*repository.MasterCatalogItem{catalogItem(cursorIDA, 1), catalogItem(cursorIDB, 2)},
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))

	out, err := uc.ListPublishedConnection(authedCtx("u1"), MasterCatalogConnectionInput{First: intPtr(5)})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(out.Items) != 2 {
		t.Fatalf("want 2 items, got %d", len(out.Items))
	}
	if out.HasNext {
		t.Fatal("want HasNext=false when no extra row returned")
	}
}

func TestListPublishedConnection_AfterWithoutFirst(t *testing.T) {
	t.Parallel()
	repo := &mockMasterCatalogRepository{
		findPublishedByIDFn: func(id domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
			return &domain.MasterCardgroup{ID: id, Name: domain.CardgroupName("Pub"), Status: domain.MasterStatusPublished}, nil
		},
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))

	after := idCursor(cursorIDA)
	_, err := uc.ListPublishedConnection(authedCtx("u1"), MasterCatalogConnectionInput{After: after})
	assertValidationError(t, err, "after", "after requires first")
	if len(repo.findPageCalls) != 0 {
		t.Fatalf("page query must not run, got %d calls", len(repo.findPageCalls))
	}
}

func TestListPublishedConnection_TotalCountOnlyRequest(t *testing.T) {
	repo := &mockMasterCatalogRepository{
		findPageTotal:  42,
		findPageResult: []*repository.MasterCatalogItem{},
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))

	out, err := uc.ListPublishedConnection(authedCtx("u1"), MasterCatalogConnectionInput{First: intPtr(0)})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total := mustCountTotal(t, out.CountTotal); total != 42 {
		t.Fatalf("want TotalCount=42 even for empty page, got %d", total)
	}
	if len(repo.findPageCalls) != 1 {
		t.Fatalf("want FindPublishedPage invoked once, got %d", len(repo.findPageCalls))
	}
}

func TestListPublishedConnection_FindPageError_Wrapped(t *testing.T) {
	boom := eris.New("db down")
	repo := &mockMasterCatalogRepository{findPageTotal: 1, findPageErr: boom}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))

	_, err := uc.ListPublishedConnection(authedCtx("u1"), MasterCatalogConnectionInput{First: intPtr(2)})
	assertInternalChain(t, err, "usecase: master catalog: find published page")
	if !errors.Is(err, boom) {
		t.Fatalf("want original find-page error in chain, got %v", err)
	}
}

func TestListPublishedConnection_FindPage_PropagatesCancelled(t *testing.T) {
	t.Parallel()
	repo := &mockMasterCatalogRepository{findPageErr: context.Canceled}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	_, err := uc.ListPublishedConnection(authedCtx("u1"), MasterCatalogConnectionInput{First: intPtr(2)})

	assertCancelled(t, err)
	require.Equal(t, context.Canceled, err, "expected unwrapped context.Canceled, got %v", err)
}

func TestListPublishedConnection_SearchNormalizedToNil(t *testing.T) {
	t.Parallel()
	repo := &mockMasterCatalogRepository{}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))

	blank := "   "
	out, err := uc.ListPublishedConnection(authedCtx("u1"), MasterCatalogConnectionInput{
		First:  intPtr(5),
		Search: &blank,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	require.Zero(t, repo.countCalls)
	mustCountTotal(t, out.CountTotal)
	require.Equal(t, 1, repo.countCalls)
	if got := repo.findPageCalls[0].Search; got != nil {
		t.Fatalf("whitespace-only search must normalize to nil for page, got %q", *got)
	}
	require.Equal(t, repo.findPageCalls[0].Search, repo.countSearch)
}

func TestListPublishedConnection_SearchTrimmed(t *testing.T) {
	t.Parallel()
	repo := &mockMasterCatalogRepository{}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))

	raw := "  hello  "
	out, err := uc.ListPublishedConnection(authedCtx("u1"), MasterCatalogConnectionInput{
		First:  intPtr(5),
		Search: &raw,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	require.Zero(t, repo.countCalls)
	mustCountTotal(t, out.CountTotal)
	require.Equal(t, 1, repo.countCalls)
	if got := repo.findPageCalls[0].Search; got == nil || *got != "hello" {
		t.Fatalf("page search must be trimmed to %q, got %v", "hello", got)
	}
	require.Equal(t, repo.findPageCalls[0].Search, repo.countSearch)
}

func TestListPublishedConnection_CursorRejectsDraftViaPublishedScope(t *testing.T) {
	t.Parallel()
	cur := idCursor(cursorForeignID)
	repo := &mockMasterCatalogRepository{
		findByIDFn: func(id domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
			return &domain.MasterCardgroup{ID: id, Name: domain.CardgroupName("Draft"), Status: domain.MasterStatusDraft}, nil
		},
		findPublishedByIDFn: func(domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
			return nil, repository.ErrNotFound
		},
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))

	_, err := uc.ListPublishedConnection(authedCtx("u1"), MasterCatalogConnectionInput{
		First: intPtr(2),
		After: cur,
	})
	var ve *ucerr.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("published cursor must hydrate via FindPublishedByID and reject a draft, got %v", err)
	}
	if ve.Field != "after" {
		t.Fatalf("want field=after, got %q", ve.Field)
	}
}

func TestListAdminConnection_CursorAcceptsDraftViaFindByID(t *testing.T) {
	t.Parallel()
	cur := idCursor(cursorForeignID)
	repo := &mockMasterCatalogRepository{
		findPageAnyStatusTotal: 1,
		findPageAnyStatus:      []*repository.MasterCatalogItem{catalogItem("x", 1)},
		findByIDFn: func(id domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
			return &domain.MasterCardgroup{ID: id, Name: domain.CardgroupName("Draft"), Status: domain.MasterStatusDraft}, nil
		},
		findPublishedByIDFn: func(domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
			return nil, repository.ErrNotFound
		},
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))

	_, err := uc.ListAdminConnection(authedCtx("admin1"), MasterCatalogConnectionInput{
		First: intPtr(2),
		After: cur,
	})
	if err != nil {
		t.Fatalf("admin cursor must hydrate a draft via FindByID, got %v", err)
	}
	if repo.findAdminCalls[0].After == nil || repo.findAdminCalls[0].After.ID != cursorForeignID {
		t.Fatalf("want after cursor id=%s hydrated, got %+v", cursorForeignID, repo.findAdminCalls[0].After)
	}
}

type mockCopyMasterToUserUC struct {
	delegateCalls int
	fn            func(ctx context.Context, masterID domain.MasterCardgroupID, ownerID domain.UserID) (CopyMasterToUserResult, error)
	seedResult    []*domain.Cardgroup
	seedErr       error
	mergeResult   *MergeMasterResult
	mergeErr      error
	previewOut    PreviewMergeResult
	previewErr    error
}

func (m *mockCopyMasterToUserUC) CopyMasterToUser(ctx context.Context, masterID domain.MasterCardgroupID, ownerID domain.UserID) (CopyMasterToUserResult, error) {
	m.delegateCalls++
	// A missing mock function would otherwise cause a nil-function panic with no attribution.
	if m.fn == nil {
		return CopyMasterToUserResult{}, eris.New("mockCopyMasterToUserUC: fn not set")
	}
	return m.fn(ctx, masterID, ownerID)
}

func (m *mockCopyMasterToUserUC) SeedForNewUser(_ context.Context, _ domain.UserID) ([]*domain.Cardgroup, error) {
	return m.seedResult, m.seedErr
}

func (m *mockCopyMasterToUserUC) MergeMasterIntoCardgroup(_ context.Context, _ domain.MasterCardgroupID, _ domain.CardgroupID, _ domain.UserID) (*MergeMasterResult, error) {
	m.delegateCalls++
	if m.mergeErr != nil {
		return nil, m.mergeErr
	}
	return m.mergeResult, nil
}

func (m *mockCopyMasterToUserUC) PreviewMergeMasterIntoCardgroup(_ context.Context, _ domain.MasterCardgroupID, _ domain.CardgroupID, _ domain.UserID) (PreviewMergeResult, error) {
	m.delegateCalls++
	if m.previewErr != nil {
		return PreviewMergeResult{}, m.previewErr
	}
	return m.previewOut, nil
}

func TestImportMaster_UnknownOrDraft_ReturnsNotFoundOutcome(t *testing.T) {
	repo := &mockMasterCatalogRepository{}
	copyUC := &mockCopyMasterToUserUC{fn: func(context.Context, domain.MasterCardgroupID, domain.UserID) (CopyMasterToUserResult, error) {
		t.Fatal("copy must not run when the master is not published")
		return CopyMasterToUserResult{}, nil
	}}
	uc := newMasterCatalogUsecasesForTest(nil, repo, copyUC, newTestAdminGate(true))

	out, err := uc.ImportMaster(authedCtx("u1"), masterTestDeckID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !out.NotFound {
		t.Fatal("expected NotFound outcome")
	}
	if out.Cardgroup != nil {
		t.Fatal("expected nil cardgroup on NotFound")
	}
}

func TestImportMaster_Published_CopiesAndReturnsCardgroup(t *testing.T) {
	repo := &mockMasterCatalogRepository{
		findPublishedByIDFn: func(id domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
			return &domain.MasterCardgroup{ID: id, Name: domain.CardgroupName("Deck"), Status: domain.MasterStatusPublished}, nil
		},
	}
	want := &domain.Cardgroup{ID: domain.CardgroupID("new-cg"), OwnerID: "u1", Name: domain.CardgroupName("Deck")}
	var gotMaster string
	var gotOwner domain.UserID
	copyUC := &mockCopyMasterToUserUC{fn: func(_ context.Context, masterID domain.MasterCardgroupID, ownerID domain.UserID) (CopyMasterToUserResult, error) {
		gotMaster, gotOwner = string(masterID), ownerID
		return CopyMasterToUserResult{Cardgroup: want}, nil
	}}
	uc := newMasterCatalogUsecasesForTest(nil, repo, copyUC, newTestAdminGate(true))

	out, err := uc.ImportMaster(authedCtx("u1"), masterTestDeckID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.NotFound {
		t.Fatal("did not expect NotFound")
	}
	if out.Cardgroup != want {
		t.Fatalf("expected the copied cardgroup, got %v", out.Cardgroup)
	}
	if gotMaster != masterTestDeckID || gotOwner != "u1" {
		t.Fatalf("copy called with (%q,%q), want (%q,u1)", gotMaster, gotOwner, masterTestDeckID)
	}
}

func TestImportMaster_CopyLimitReached_ReturnsLimitOutcome(t *testing.T) {
	repo := &mockMasterCatalogRepository{
		findPublishedByIDFn: func(id domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
			return &domain.MasterCardgroup{ID: id, Name: domain.CardgroupName("Deck"), Status: domain.MasterStatusPublished}, nil
		},
	}
	want := &CardgroupLimitInfo{Limit: domain.GeneralUserCardgroupLimit, Current: domain.GeneralUserCardgroupLimit}
	copyUC := &mockCopyMasterToUserUC{fn: func(_ context.Context, _ domain.MasterCardgroupID, _ domain.UserID) (CopyMasterToUserResult, error) {
		return CopyMasterToUserResult{LimitReached: want}, nil
	}}
	uc := newMasterCatalogUsecasesForTest(nil, repo, copyUC, newTestAdminGate(false))

	out, err := uc.ImportMaster(authedCtx("u1"), masterTestDeckID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.LimitReached == nil || *out.LimitReached != *want {
		t.Fatalf("limit info = %+v, want %+v", out.LimitReached, *want)
	}
	if out.Cardgroup != nil || out.NotFound {
		t.Fatalf("expected only LimitReached set, got %+v", out)
	}
}

func TestImportMaster_CopyError_Wrapped(t *testing.T) {
	repo := &mockMasterCatalogRepository{
		findPublishedByIDFn: func(id domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
			return &domain.MasterCardgroup{ID: id, Name: domain.CardgroupName("Deck"), Status: domain.MasterStatusPublished}, nil
		},
	}
	copyUC := &mockCopyMasterToUserUC{fn: func(context.Context, domain.MasterCardgroupID, domain.UserID) (CopyMasterToUserResult, error) {
		return CopyMasterToUserResult{}, eris.New("boom")
	}}
	uc := newMasterCatalogUsecasesForTest(nil, repo, copyUC, newTestAdminGate(true))

	_, err := uc.ImportMaster(authedCtx("u1"), masterTestDeckID)
	assertInternalChain(t, err, "usecase: master catalog: import: copy master to user")
}

func TestSeedDefaultStarters_DeletedOwner_ReturnsUnauthenticated(t *testing.T) {
	deck := &mockCopyMasterToUserUC{
		seedErr: eris.Wrap(repository.ErrCardgroupOwnerNotFound, "usecase: master deck: seed for new user"),
	}
	uc := newMasterCatalogUsecasesForTest(nil, &mockMasterCatalogRepository{}, deck, newTestAdminGate(true))

	_, err := uc.SeedDefaultStarters(authedCtx("deleted-user"))

	assertUnauthenticated(t, err)
}

func TestImportMaster_VerifyPublishedError_Wrapped(t *testing.T) {
	repo := &mockMasterCatalogRepository{
		findPublishedByIDFn: func(domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
			return nil, eris.New("db down")
		},
	}
	copyUC := &mockCopyMasterToUserUC{fn: func(context.Context, domain.MasterCardgroupID, domain.UserID) (CopyMasterToUserResult, error) {
		t.Fatal("copy must not run when the published-check fails")
		return CopyMasterToUserResult{}, nil
	}}
	uc := newMasterCatalogUsecasesForTest(nil, repo, copyUC, newTestAdminGate(true))

	_, err := uc.ImportMaster(authedCtx("u1"), masterTestDeckID)
	assertInternalChain(t, err, "usecase: master catalog: import: verify published")
}

func TestFindPublishedMaster_Unauthenticated(t *testing.T) {
	uc := newMasterCatalogUsecasesForTest(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(true))

	_, err := uc.FindPublishedMaster(context.Background(), masterTestDeckID)
	if !errors.Is(err, ucerr.ErrUnauthenticated) {
		t.Fatalf("expected ErrUnauthenticated, got %v", err)
	}
}

// Callers must not be able to distinguish a draft from a nonexistent deck.
func TestFindPublishedMaster_DraftOrUnknown_ReturnsNil(t *testing.T) {
	repo := &mockMasterCatalogRepository{
		findPublishedByIDFn: func(domain.MasterCardgroupID) (*domain.MasterCardgroup, error) { return nil, repository.ErrNotFound },
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))

	got, err := uc.FindPublishedMaster(authedCtx("u1"), masterTestDeckID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil deck for unknown/draft id, got %+v", got)
	}
}

func TestFindPublishedMaster_Success(t *testing.T) {
	want := &domain.MasterCardgroup{ID: masterTestDeckID, Name: domain.CardgroupName("Deck"), Status: domain.MasterStatusPublished, Version: 1}
	repo := &mockMasterCatalogRepository{
		findPublishedByIDFn: func(id domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
			if id != masterTestDeckID {
				t.Fatalf("FindPublishedByID called with %q, want %q", id, masterTestDeckID)
			}
			return want, nil
		},
		countCardsRes: 7,
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))

	got, err := uc.FindPublishedMaster(authedCtx("u1"), masterTestDeckID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got == nil || got.Master != want {
		t.Fatalf("expected the published deck, got %+v", got)
	}
	if got.CardCount != 7 {
		t.Fatalf("expected CardCount 7, got %d", got.CardCount)
	}
}

func TestFindPublishedMaster_InfraError_Wrapped(t *testing.T) {
	repo := &mockMasterCatalogRepository{
		findPublishedByIDFn: func(domain.MasterCardgroupID) (*domain.MasterCardgroup, error) { return nil, eris.New("db down") },
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))

	_, err := uc.FindPublishedMaster(authedCtx("u1"), masterTestDeckID)
	assertInternalChain(t, err, "usecase: master catalog: find published master")
}

func TestFindPublishedMaster_ContextCancelled_PassesThrough(t *testing.T) {
	repo := &mockMasterCatalogRepository{
		findPublishedByIDFn: func(domain.MasterCardgroupID) (*domain.MasterCardgroup, error) { return nil, context.Canceled },
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))

	_, err := uc.FindPublishedMaster(authedCtx("u1"), masterTestDeckID)
	assertCancelled(t, err)
	if err != context.Canceled {
		t.Fatalf("expected unwrapped context.Canceled, got %v", err)
	}
}

func TestFindPublishedMaster_CountCardsInfraError_Wrapped(t *testing.T) {
	deck := &domain.MasterCardgroup{ID: masterTestDeckID, Name: domain.CardgroupName("Deck"), Status: domain.MasterStatusPublished, Version: 1}
	repo := &mockMasterCatalogRepository{
		findPublishedByIDFn: func(domain.MasterCardgroupID) (*domain.MasterCardgroup, error) { return deck, nil },
		countCardsErr:       eris.New("count down"),
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))

	_, err := uc.FindPublishedMaster(authedCtx("u1"), masterTestDeckID)
	assertInternalChain(t, err, "usecase: master catalog: find published master: count cards")
}

func TestFindPublishedMaster_CountCards_PropagatesCancelled(t *testing.T) {
	deck := &domain.MasterCardgroup{ID: masterTestDeckID, Name: domain.CardgroupName("Deck"), Status: domain.MasterStatusPublished, Version: 1}
	repo := &mockMasterCatalogRepository{
		findPublishedByIDFn: func(domain.MasterCardgroupID) (*domain.MasterCardgroup, error) { return deck, nil },
		countCardsErr:       context.Canceled,
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))

	_, err := uc.FindPublishedMaster(authedCtx("u1"), masterTestDeckID)
	assertCancelled(t, err)
	if err != context.Canceled {
		t.Fatalf("expected unwrapped context.Canceled, got %v", err)
	}
}

func TestSeedDefaultStarters_Unauthenticated_ReturnsErrUnauthenticated(t *testing.T) {
	uc := newMasterCatalogUsecasesForTest(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	_, err := uc.SeedDefaultStarters(context.Background())
	if !errors.Is(err, ucerr.ErrUnauthenticated) {
		t.Fatalf("expected ErrUnauthenticated, got %v", err)
	}
}

func TestSeedDefaultStarters_HappyPath_ReturnsSeededCardgroups(t *testing.T) {
	want := []*domain.Cardgroup{{ID: domain.CardgroupID("cg-1"), OwnerID: "user-1", Name: domain.CardgroupName("Starter")}}
	deck := &mockCopyMasterToUserUC{seedResult: want}
	uc := newMasterCatalogUsecasesForTest(nil, &mockMasterCatalogRepository{}, deck, newTestAdminGate(true))
	got, err := uc.SeedDefaultStarters(authedCtx("user-1"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].ID != "cg-1" {
		t.Fatalf("expected seeded cardgroup cg-1, got %+v", got)
	}
}

func TestSeedDefaultStarters_NoDefaults_ReturnsEmpty(t *testing.T) {
	deck := &mockCopyMasterToUserUC{seedResult: nil}
	uc := newMasterCatalogUsecasesForTest(nil, &mockMasterCatalogRepository{}, deck, newTestAdminGate(true))
	got, err := uc.SeedDefaultStarters(authedCtx("user-1"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected empty slice, got %+v", got)
	}
}

func TestSeedDefaultStarters_InfraError_WrapsChain(t *testing.T) {
	deck := &mockCopyMasterToUserUC{seedErr: eris.New("db down")}
	uc := newMasterCatalogUsecasesForTest(nil, &mockMasterCatalogRepository{}, deck, newTestAdminGate(true))
	_, err := uc.SeedDefaultStarters(authedCtx("user-1"))
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	assertInternalChain(t, err, "usecase: master catalog: seed default starters")
}

func TestSeedDefaultStarters_ContextCancelled_PassesThrough(t *testing.T) {
	deck := &mockCopyMasterToUserUC{seedErr: context.Canceled}
	uc := newMasterCatalogUsecasesForTest(nil, &mockMasterCatalogRepository{}, deck, newTestAdminGate(true))
	_, err := uc.SeedDefaultStarters(authedCtx("user-1"))
	if err != context.Canceled {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestMasterCatalogImportUsecase_MergeMaster_Success_PassesCounts(t *testing.T) {
	t.Parallel()
	cg := &domain.Cardgroup{
		ID:      domain.CardgroupID(masterTestDestID),
		OwnerID: domain.UserID("owner"),
		Name:    domain.CardgroupName("My Deck"),
	}
	repo := &mockMasterCatalogRepository{
		findPublishedByIDFn: func(id domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
			return &domain.MasterCardgroup{ID: id, Name: domain.CardgroupName("Master"), Status: domain.MasterStatusPublished}, nil
		},
	}
	deck := &mockCopyMasterToUserUC{
		mergeResult: &MergeMasterResult{Cardgroup: cg, Added: 5, Updated: 2},
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, deck, newTestAdminGate(true))

	out, err := uc.MergeMaster(authedCtx("u1"), MergeMasterInput{MasterCardgroupID: masterTestDeckID, CardgroupID: masterTestDestID})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.NotFound {
		t.Fatal("expected NotFound=false on happy path")
	}
	if out.Added != 5 {
		t.Fatalf("want Added=5, got %d", out.Added)
	}
	if out.Updated != 2 {
		t.Fatalf("want Updated=2, got %d", out.Updated)
	}
	if out.Cardgroup == nil {
		t.Fatal("expected non-nil Cardgroup")
	}
	if string(out.Cardgroup.ID) != masterTestDestID {
		t.Fatalf("want Cardgroup.ID=%q, got %q", masterTestDestID, out.Cardgroup.ID)
	}
}

func TestMasterCatalogImportUsecase_MergeMaster_WrappedValidationError_StillClassifies(t *testing.T) {
	t.Parallel()
	repo := &mockMasterCatalogRepository{
		findPublishedByIDFn: func(id domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
			return &domain.MasterCardgroup{ID: id, Name: domain.CardgroupName("Master"), Status: domain.MasterStatusPublished}, nil
		},
	}
	deck := &mockCopyMasterToUserUC{
		mergeErr: ucerr.NewValidationError("cardgroupId", "cardgroup not found"),
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, deck, newTestAdminGate(true))

	_, err := uc.MergeMaster(authedCtx("u1"), MergeMasterInput{MasterCardgroupID: masterTestDeckID, CardgroupID: masterTestDestID})
	if err == nil {
		t.Fatal("expected error from merge delegate")
	}
	var ve *ucerr.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("ValidationError must survive eris.Wrap chain, got %T: %v", err, err)
	}
	if ve.Field != "cardgroupId" {
		t.Fatalf("want Field=cardgroupId, got %q", ve.Field)
	}
}

func TestMasterCatalogImportUsecase_MergeMaster_DelegateError_Wrapped(t *testing.T) {
	t.Parallel()
	repo := &mockMasterCatalogRepository{
		findPublishedByIDFn: func(id domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
			return &domain.MasterCardgroup{ID: id, Name: domain.CardgroupName("Master"), Status: domain.MasterStatusPublished}, nil
		},
	}
	deck := &mockCopyMasterToUserUC{mergeErr: errors.New("db down")}
	uc := newMasterCatalogUsecasesForTest(nil, repo, deck, newTestAdminGate(true))

	_, err := uc.MergeMaster(authedCtx("u1"), MergeMasterInput{MasterCardgroupID: masterTestDeckID, CardgroupID: masterTestDestID})
	assertInternalChain(t, err, "usecase: master catalog: merge: merge master into cardgroup")
}

func TestMasterCatalogImportUsecase_MergeMaster_UnpublishCommitsAfterGate_NoCardsImported(t *testing.T) {
	t.Parallel()
	const ownerID = "u1"
	const destID = "22222222-2222-7222-8222-222222222222"
	const masterID = masterTestDeckID

	deckCG := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Master")}}
	userCard := &fakeUserCardRepo{}
	repo := &mockMasterCatalogRepository{
		findPublishedByIDFn: func(id domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
			delete(deckCG.byID, string(id))
			return &domain.MasterCardgroup{ID: id, Name: domain.CardgroupName("Master"), Status: domain.MasterStatusPublished}, nil
		},
	}
	deck := NewMasterDeckUsecase(
		deckCG,
		&fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{
			// Master cards survive unpublishing, so only the publication check can prevent the merge.
			masterID: {masterCard("mc-1", masterID, "alpha", "first", 0)},
		}},
		userCard,
		&fakeUserCG{byID: map[string]*domain.Cardgroup{destID: mustCardgroup(t, destID, ownerID, "My Deck")}},
		&mockAdminRoleTxReader{},
		stubTxRunner,
		newTestLogger(),
	)
	uc := newMasterCatalogUsecasesForTest(nil, repo, deck, newTestAdminGate(true))

	out, err := uc.MergeMaster(authedCtx(ownerID), MergeMasterInput{MasterCardgroupID: masterID, CardgroupID: destID})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !out.NotFound {
		t.Fatal("an unpublish committed after the gate must yield the not-found outcome")
	}
	if out.Cardgroup != nil {
		t.Fatal("expected nil cardgroup on NotFound")
	}
	if userCard.upsertCall != 0 || len(userCard.captured) != 0 {
		t.Fatalf("no cards may be imported, got %d upsert calls", userCard.upsertCall)
	}
	if len(deckCG.txHandles) != 1 {
		t.Fatalf("the merge must probe the master on its transaction exactly once, got %d", len(deckCG.txHandles))
	}
	if deckCG.pooledCalls != 0 {
		t.Fatalf("the merge must not probe the master on a pooled connection, got %d calls", deckCG.pooledCalls)
	}
}

// A learner should never see a preview tally for a deck the merge will refuse.
func TestMasterCatalogImportUsecase_PreviewMergeMaster_UnpublishCommitsAfterGate_ReturnsNotFoundOutcome(t *testing.T) {
	t.Parallel()
	const ownerID = "u1"
	const destID = "22222222-2222-7222-8222-222222222222"
	const masterID = masterTestDeckID

	deckCG := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Master")}}
	userCard := &fakeUserCardRepo{}
	repo := &mockMasterCatalogRepository{
		findPublishedByIDFn: func(id domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
			delete(deckCG.byID, string(id))
			return &domain.MasterCardgroup{ID: id, Name: domain.CardgroupName("Master"), Status: domain.MasterStatusPublished}, nil
		},
	}
	deck := NewMasterDeckUsecase(
		deckCG,
		&fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{
			masterID: {masterCard("mc-1", masterID, "alpha", "first", 0)},
		}},
		userCard,
		&fakeUserCG{byID: map[string]*domain.Cardgroup{destID: mustCardgroup(t, destID, ownerID, "My Deck")}},
		&mockAdminRoleTxReader{},
		stubTxRunner,
		newTestLogger(),
	)
	uc := newMasterCatalogUsecasesForTest(nil, repo, deck, newTestAdminGate(true))

	out, err := uc.PreviewMergeMaster(authedCtx(ownerID), MergeMasterInput{MasterCardgroupID: masterID, CardgroupID: destID})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !out.NotFound {
		t.Fatal("the dry run must report not-found for the same state the merge refuses")
	}
	if out.Added != 0 || out.Updated != 0 {
		t.Fatalf("no tally may be reported on the not-found path, got %+v", out)
	}
	if userCard.countFrontsCalls != 0 {
		t.Fatalf("no overlap tally may be computed, got %d calls", userCard.countFrontsCalls)
	}
}

// Reporting a missing master would hide both the committed merge and the concurrent destination deletion.
func TestMasterCatalogImportUsecase_MergeMaster_DestVanishedAfterCommit_NotNotFoundOutcome(t *testing.T) {
	t.Parallel()
	const ownerID = "u1"
	const destID = "22222222-2222-7222-8222-222222222222"
	const masterID = masterTestDeckID

	repo := &mockMasterCatalogRepository{
		findPublishedByIDFn: func(id domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
			return &domain.MasterCardgroup{ID: id, Name: domain.CardgroupName("Master"), Status: domain.MasterStatusPublished}, nil
		},
	}
	deck := NewMasterDeckUsecase(
		&fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Master")}},
		&fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{
			masterID: {masterCard("mc-1", masterID, "alpha", "first", 0)},
		}},
		&fakeUserCardRepo{},
		&fakeUserCG{
			byID:              map[string]*domain.Cardgroup{destID: mustCardgroup(t, destID, ownerID, "My Deck")},
			findByIDErr:       repository.ErrNotFound,
			findByIDErrOnCall: 2,
		},
		&mockAdminRoleTxReader{},
		stubTxRunner,
		newTestLogger(),
	)
	uc := newMasterCatalogUsecasesForTest(nil, repo, deck, newTestAdminGate(true))

	out, err := uc.MergeMaster(authedCtx(ownerID), MergeMasterInput{MasterCardgroupID: masterID, CardgroupID: destID})
	if out.NotFound {
		t.Fatal("a vanished destination must not be reported as a missing master")
	}
	assertInternalChain(t, err, "usecase: master catalog: merge: merge master into cardgroup")
}

// An empty subject would give the copy and merge operations an empty owner ID.
func TestMasterCatalog_EmptySubCaller_RejectedAsUnauthenticated(t *testing.T) {
	t.Parallel()
	ctx := auth.ContextWithUser(context.Background(), &auth.AuthUser{Sub: ""})
	uc := newMasterCatalogUsecasesForTest(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(true))

	t.Run("ImportMaster", func(t *testing.T) {
		t.Parallel()
		if _, err := uc.ImportMaster(ctx, masterTestDeckID); !errors.Is(err, ucerr.ErrUnauthenticated) {
			t.Fatalf("expected ErrUnauthenticated, got %v", err)
		}
	})
	t.Run("MergeMaster", func(t *testing.T) {
		t.Parallel()
		if _, err := uc.MergeMaster(ctx, MergeMasterInput{MasterCardgroupID: masterTestDeckID, CardgroupID: masterTestDestID}); !errors.Is(err, ucerr.ErrUnauthenticated) {
			t.Fatalf("expected ErrUnauthenticated, got %v", err)
		}
	})
	t.Run("PreviewMergeMaster", func(t *testing.T) {
		t.Parallel()
		if _, err := uc.PreviewMergeMaster(ctx, MergeMasterInput{MasterCardgroupID: masterTestDeckID, CardgroupID: masterTestDestID}); !errors.Is(err, ucerr.ErrUnauthenticated) {
			t.Fatalf("expected ErrUnauthenticated, got %v", err)
		}
	})
}

func TestPreviewMergeMaster_HappyPathDelegatesToDeckUC(t *testing.T) {
	t.Parallel()
	repo := &mockMasterCatalogRepository{
		findPublishedByIDFn: func(id domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
			return &domain.MasterCardgroup{ID: id, Name: domain.CardgroupName("Starter"), Status: domain.MasterStatusPublished}, nil
		},
	}
	deck := &mockCopyMasterToUserUC{
		previewOut: PreviewMergeResult{Added: 3, Updated: 1},
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, deck, newTestAdminGate(true))

	out, err := uc.PreviewMergeMaster(authedCtx("u1"), MergeMasterInput{MasterCardgroupID: masterTestDeckID, CardgroupID: masterTestDestID})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.NotFound {
		t.Fatal("expected NotFound=false for a published master")
	}
	if out.Added != 3 || out.Updated != 1 {
		t.Fatalf("expected Added=3 Updated=1, got Added=%d Updated=%d", out.Added, out.Updated)
	}
}

func TestListPublishedConnection_V1Cursor_HydratesSortOrderFromRow(t *testing.T) {
	t.Parallel()

	repo := &mockMasterCatalogRepository{
		findPublishedByIDFn: func(id domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
			mcg := catalogItem(string(id), 0).Cardgroup
			mcg.SortOrder = 7
			return mcg, nil
		},
	}
	uc := NewMasterCatalogUsecase(repo)

	_, err := uc.ListPublishedConnection(authedCtx("u1"), MasterCatalogConnectionInput{
		First: intPtr(2),
		After: idCursor(cursorIDA),
	})
	require.NoError(t, err)
	require.Len(t, repo.findPageCalls, 1)
	after := repo.findPageCalls[0].After
	require.NotNil(t, after)
	require.NotNil(t, after.SortOrder, "expected sort order from the cursor row")
	require.Equal(t, 7, *after.SortOrder)
}

// An admin can change sort_order between page requests.
func TestListPublishedConnection_V2Cursor_UsesEmbeddedOrderKey(t *testing.T) {
	t.Parallel()

	cur := orderedCursor(cursorIDA, PageOrdering{OrderBy: "sort_order", Direction: string(repository.SortAsc)}, "7")
	repo := &mockMasterCatalogRepository{
		findPublishedByIDFn: func(id domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
			mcg := catalogItem(string(id), 0).Cardgroup
			mcg.SortOrder = 999
			return mcg, nil
		},
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))

	_, err := uc.ListPublishedConnection(authedCtx("u1"), MasterCatalogConnectionInput{
		First: intPtr(2),
		After: cur,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(repo.findPageCalls) != 1 {
		t.Fatalf("want 1 FindPublishedPage call, got %d", len(repo.findPageCalls))
	}
	after := repo.findPageCalls[0].After
	if after == nil || after.SortOrder == nil {
		t.Fatalf("want a hydrated after cursor, got %+v", after)
	}
	if *after.SortOrder != 7 {
		t.Fatalf("after.SortOrder = %d, want the captured 7 (not the current 999)", *after.SortOrder)
	}
	if after.ID != cursorIDA {
		t.Fatalf("after.ID = %q, want %q", after.ID, cursorIDA)
	}
}

// Trusting the embedded order key alone would leak the existence of draft decks.
func TestListPublishedConnection_V2Cursor_DraftScopeStillEnforced(t *testing.T) {
	t.Parallel()

	cur := orderedCursor(cursorForeignID, PageOrdering{OrderBy: "sort_order", Direction: string(repository.SortAsc)}, "7")
	repo := &mockMasterCatalogRepository{
		findByIDFn: func(id domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
			return masterCardgroup(string(id)), nil
		},
		findPublishedByIDFn: func(domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
			return nil, repository.ErrNotFound
		},
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))

	_, err := uc.ListPublishedConnection(authedCtx("u1"), MasterCatalogConnectionInput{
		First: intPtr(2),
		After: cur,
	})
	assertValidationError(t, err, "after", "cursor not found")
}

func TestListPublishedConnection_CarriesOrderingAndOrderKeys(t *testing.T) {
	t.Parallel()

	first := catalogItem(cursorIDA, 1)
	first.Cardgroup.SortOrder = 3
	second := catalogItem(cursorIDB, 2)
	second.Cardgroup.SortOrder = 5
	repo := &mockMasterCatalogRepository{
		findPageTotal:  2,
		findPageResult: []*repository.MasterCatalogItem{first, second},
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))

	out, err := uc.ListPublishedConnection(authedCtx("u1"), MasterCatalogConnectionInput{First: intPtr(5)})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := PageOrdering{
		OrderBy:   "sort_order",
		Direction: string(repository.SortAsc),
	}
	if out.Ordering != want {
		t.Fatalf("Ordering = %+v, want %+v", out.Ordering, want)
	}
	if out.OrderKeys[cursorIDA] != "3" || out.OrderKeys[cursorIDB] != "5" {
		t.Fatalf("OrderKeys = %v, want %s=3 %s=5", out.OrderKeys, cursorIDA, cursorIDB)
	}
}

func TestMasterCatalogOrderKeyCodec(t *testing.T) {
	t.Parallel()

	mcg := &domain.MasterCardgroup{ID: cursorIDA, Name: domain.CardgroupName("Deck m1"), SortOrder: -4}

	gotKey := masterCatalogOrderKey(mcg)
	if gotKey != "-4" {
		t.Fatalf("key = %q, want %q", gotKey, "-4")
	}
	repo := &mockMasterCatalogRepository{
		findPageTotal:  1,
		findPageResult: []*repository.MasterCatalogItem{{Cardgroup: mcg}},
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	out, err := uc.ListPublishedConnection(authedCtx("u1"), MasterCatalogConnectionInput{First: intPtr(5)})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.OrderKeys[cursorIDA] != "-4" {
		t.Fatalf("OrderKeys = %v, want %s=-4", out.OrderKeys, cursorIDA)
	}
	c := &repository.MasterCatalogCursor{ID: cursorIDA}
	if err := applyMasterCatalogOrderKey(c, gotKey); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.SortOrder == nil || *c.SortOrder != -4 {
		t.Fatalf("want SortOrder=-4, got %+v", c)
	}

	err = applyMasterCatalogOrderKey(&repository.MasterCatalogCursor{}, "not-an-int")
	if !errors.Is(err, errCursorKeyMalformed) {
		t.Fatalf("want errCursorKeyMalformed, got %v", err)
	}
}

func TestFindPublishedMaster_MalformedID_ReturnsNil(t *testing.T) {
	t.Parallel()
	for _, id := range malformedMasterIDs() {
		repo := &mockMasterCatalogRepository{}
		uc := NewMasterCatalogUsecase(repo)
		out, err := uc.FindPublishedMaster(authedCtx("u1"), id)
		require.NoError(t, err)
		require.Nil(t, out)
		require.Zero(t, repo.deckReadCalls)
	}
}

func TestImportMaster_MalformedID_NotFound(t *testing.T) {
	t.Parallel()
	for _, id := range malformedMasterIDs() {
		repo := &fakePublishedMasterFinder{}
		deck := &mockCopyMasterToUserUC{}
		uc := NewMasterCatalogImportUsecase(repo, deck)
		out, err := uc.ImportMaster(authedCtx("u1"), id)
		require.NoError(t, err)
		require.Equal(t, ImportMasterOutcome{NotFound: true}, out)
		require.False(t, repo.called)
		require.Zero(t, deck.delegateCalls)
	}
}

func TestMergeMaster_MalformedMasterID_NotFound(t *testing.T) {
	t.Parallel()
	for _, id := range malformedMasterIDs() {
		repo := &fakePublishedMasterFinder{}
		deck := &mockCopyMasterToUserUC{}
		uc := NewMasterCatalogImportUsecase(repo, deck)
		out, err := uc.MergeMaster(authedCtx("u1"), MergeMasterInput{MasterCardgroupID: id, CardgroupID: masterTestDestID})
		require.NoError(t, err)
		require.Equal(t, MergeMasterOutcome{NotFound: true}, out)
		require.False(t, repo.called)
		require.Zero(t, deck.delegateCalls)
	}
}

func TestMergeMaster_MalformedCardgroupID_CardgroupNotFound(t *testing.T) {
	t.Parallel()
	for _, id := range malformedMasterIDs() {
		finder := &fakePublishedMasterFinder{}
		deck := &mockCopyMasterToUserUC{}
		uc := NewMasterCatalogImportUsecase(finder, deck)
		out, err := uc.MergeMaster(authedCtx("u1"), MergeMasterInput{MasterCardgroupID: masterTestDeckID, CardgroupID: id})
		assertValidationError(t, err, "cardgroupId", "cardgroup not found")
		require.Zero(t, out)
		require.True(t, finder.called)
		require.Zero(t, deck.delegateCalls)
	}
}

func TestPreviewMergeMaster_MalformedCardgroupID_CardgroupNotFound(t *testing.T) {
	t.Parallel()
	for _, id := range malformedMasterIDs() {
		finder := &fakePublishedMasterFinder{}
		deck := &mockCopyMasterToUserUC{}
		uc := NewMasterCatalogImportUsecase(finder, deck)
		out, err := uc.PreviewMergeMaster(authedCtx("u1"), MergeMasterInput{MasterCardgroupID: masterTestDeckID, CardgroupID: id})
		assertValidationError(t, err, "cardgroupId", "cardgroup not found")
		require.Zero(t, out)
		require.True(t, finder.called)
		require.Zero(t, deck.delegateCalls)
	}
}
