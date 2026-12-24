package usecase

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/notion"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

type stubNotionFetcher struct {
	pages []notion.Page
	err   error
	calls int
	ids   []string
}

func (s *stubNotionFetcher) FetchPages(_ context.Context, ids []string) ([]notion.Page, error) {
	s.calls++
	s.ids = append([]string(nil), ids...)
	if s.err != nil {
		return nil, s.err
	}
	return s.pages, nil
}

type mockMasterCardgroupRepo struct {
	cg          *domain.MasterCardgroup
	err         error
	calls       int
	name        domain.CardgroupName
	lookupTx    repository.Tx
	createCalls int
	createTx    repository.Tx
	created     *domain.MasterCardgroup
	createErr   error
}

func (m *mockMasterCardgroupRepo) LockAndFindByNameTx(_ context.Context, tx repository.Tx, name domain.CardgroupName) (*domain.MasterCardgroup, error) {
	m.calls++
	m.name = name
	m.lookupTx = tx
	if m.err != nil {
		return nil, m.err
	}
	if m.cg == nil {
		return nil, repository.ErrNotFound
	}
	return m.cg, nil
}

func (m *mockMasterCardgroupRepo) CreateTx(_ context.Context, tx repository.Tx, deck *domain.MasterCardgroup) error {
	m.createCalls++
	m.createTx = tx
	m.created = deck
	return m.createErr
}

type mockMasterCardRepo struct {
	existingFronts []string
	upsertResult   repository.UpsertManyTxResult
	upsertErr      error
	listErr        error
	deleteErr      error

	upserted          []*domain.MasterCard
	deletedFronts     []string
	upsertTx          repository.Tx
	onUpsert          func()
	upsertCalls       int
	listCalls         int
	deleteCalls       int
	deleteAffected    int64
	listCardgroupID   string
	deleteCardgroupID string
}

func (m *mockMasterCardRepo) UpsertManyTx(_ context.Context, tx repository.Tx, cards []*domain.MasterCard) (repository.UpsertManyTxResult, error) {
	m.upsertCalls++
	m.upsertTx = tx
	if m.onUpsert != nil {
		m.onUpsert()
	}
	for _, card := range cards {
		clone := *card
		m.upserted = append(m.upserted, &clone)
	}
	if m.upsertErr != nil {
		return repository.UpsertManyTxResult{}, m.upsertErr
	}
	return m.upsertResult, nil
}

func (m *mockMasterCardRepo) ListFrontsByMasterCardgroupTx(_ context.Context, _ repository.Tx, id domain.MasterCardgroupID) ([]string, error) {
	m.listCalls++
	m.listCardgroupID = string(id)
	if m.listErr != nil {
		return nil, m.listErr
	}
	return append([]string(nil), m.existingFronts...), nil
}

func (m *mockMasterCardRepo) DeleteByMasterCardgroupAndFrontsTx(_ context.Context, _ repository.Tx, id domain.MasterCardgroupID, fronts []string) (int64, error) {
	m.deleteCalls++
	m.deleteCardgroupID = string(id)
	m.deletedFronts = append([]string(nil), fronts...)
	if m.deleteErr != nil {
		return 0, m.deleteErr
	}
	if m.deleteAffected != 0 {
		return m.deleteAffected, nil
	}
	return int64(len(fronts)), nil
}

func TestMasterNotionSyncUsecase_FirstSync_CreatesDraftDeckInsidePersistTx(t *testing.T) {
	t.Parallel()
	fetcher := &stubNotionFetcher{pages: []notion.Page{{ID: "A", Text: "apple " + uniqueBack(1)}}}
	groups := &mockMasterCardgroupRepo{}
	cards := &mockMasterCardRepo{onUpsert: func() {
		require.Equal(t, 1, groups.createCalls, "CreateTx must precede UpsertManyTx")
	}}
	tx, calls := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, groups, cards, tx, newTestLogger())

	out, err := uc.Sync(context.Background(), SyncToMasterInput{PageIDs: []string{"A"}, MasterCardgroupName: "English"})
	require.NoError(t, err)
	require.Equal(t, 1, *calls)
	require.Equal(t, 1, groups.calls)
	require.Equal(t, 1, groups.createCalls)
	require.Equal(t, 1, cards.upsertCalls)
	require.NotNil(t, groups.lookupTx)
	require.Same(t, groups.lookupTx, groups.createTx)
	require.Same(t, groups.createTx, cards.upsertTx)
	deck := groups.created
	require.NotNil(t, deck)
	require.NotEmpty(t, deck.ID)
	require.Equal(t, string(deck.ID), out.CardgroupID)
	require.Equal(t, "English", deck.Name.String())
	require.Equal(t, domain.MasterStatusDraft, deck.Status)
	require.Nil(t, deck.Description.Ptr())
	require.False(t, deck.IsDefaultStarter)
	require.Zero(t, deck.SortOrder)
	require.Equal(t, 1, deck.Version)
	require.Len(t, cards.upserted, 1)
	require.Equal(t, deck.ID, cards.upserted[0].MasterCardgroupID)
}

func TestMasterNotionSyncUsecase_ExistingDeck_DoesNotCreate(t *testing.T) {
	t.Parallel()
	fetcher := &stubNotionFetcher{pages: []notion.Page{{ID: "A", Text: "apple " + uniqueBack(1)}}}
	groups := &mockMasterCardgroupRepo{cg: &domain.MasterCardgroup{ID: "mcg-target"}}
	cards := &mockMasterCardRepo{}
	tx, _ := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, groups, cards, tx, newTestLogger())

	out, err := uc.Sync(context.Background(), SyncToMasterInput{PageIDs: []string{"A"}, MasterCardgroupName: "English"})
	require.NoError(t, err)
	require.Zero(t, groups.createCalls)
	require.Equal(t, string(groups.cg.ID), out.CardgroupID)
	require.Len(t, cards.upserted, 1)
	require.Equal(t, groups.cg.ID, cards.upserted[0].MasterCardgroupID)
}

func TestMasterNotionSyncUsecase_UsesOneInstant(t *testing.T) {
	t.Parallel()
	fetcher := &stubNotionFetcher{pages: []notion.Page{
		{ID: "page-1", Text: "apple " + uniqueBack(1) + "\nbanana " + uniqueBack(2) + "\n"},
	}}
	cardgroups := &mockMasterCardgroupRepo{}
	cards := &mockMasterCardRepo{upsertResult: repository.UpsertManyTxResult{Inserted: 2}}
	tx, _ := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, newTestLogger())
	now := time.Date(2024, 1, 2, 3, 4, 5, 0, time.FixedZone("UTC+9", 9*60*60))
	clock := &advancingClock{fixedClock{now: now}}
	uc.clock = clock

	out, err := uc.Sync(context.Background(), SyncToMasterInput{
		PageIDs:             []string{"page-1"},
		MasterCardgroupName: "English",
	})
	require.NoError(t, err)
	require.Equal(t, int64(2), out.Inserted)
	require.Equal(t, 1, cardgroups.calls)
	require.NotNil(t, cardgroups.created)
	require.Equal(t, now.UTC(), cardgroups.created.CreatedAt)
	require.Len(t, cards.upserted, 2)
	for _, card := range cards.upserted {
		require.Equal(t, cardgroups.created.CreatedAt, card.CreatedAt)
	}
	require.Equal(t, now.Add(time.Second), clock.now)
}

func TestMasterNotionSyncUsecase_DiffMerge(t *testing.T) {
	t.Parallel()

	fetcher := &stubNotionFetcher{pages: []notion.Page{
		{
			ID:   "page-1",
			Text: "apple " + uniqueBack(1) + "\nbanana " + uniqueBack(2) + "\n",
		},
	}}
	cardgroups := &mockMasterCardgroupRepo{cg: &domain.MasterCardgroup{ID: "mcg-target"}}
	cards := &mockMasterCardRepo{
		existingFronts: []string{"apple", "banana", "stale"},
		upsertResult:   repository.UpsertManyTxResult{Inserted: 1, Updated: 1},
	}
	tx, txCalls := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, newTestLogger())

	out, err := uc.Sync(context.Background(), SyncToMasterInput{
		PageIDs:             []string{" page-1 ", "page-1"},
		MasterCardgroupName: "English",
	})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if out.CardgroupID != "mcg-target" {
		t.Fatalf("CardgroupID = %q, want mcg-target", out.CardgroupID)
	}
	if out.Inserted != 1 || out.Updated != 1 || out.Deleted != 1 {
		t.Fatalf("counts = (%d,%d,%d), want (1,1,1)", out.Inserted, out.Updated, out.Deleted)
	}
	if len(out.Parsed) != 2 {
		t.Fatalf("Parsed len = %d, want 2", len(out.Parsed))
	}
	if cardgroups.name != "English" {
		t.Fatalf("LockAndFindByNameTx name = %q, want English", cardgroups.name)
	}
	if len(fetcher.ids) != 1 || fetcher.ids[0] != "page-1" {
		t.Fatalf("fetch ids = %v, want [page-1]", fetcher.ids)
	}
	if len(cards.upserted) != 2 {
		t.Fatalf("upserted len = %d, want 2", len(cards.upserted))
	}
	if cards.upserted[0].MasterCardgroupID != "mcg-target" {
		t.Fatalf("upserted master cardgroup = %q, want mcg-target", cards.upserted[0].MasterCardgroupID)
	}
	if cards.listCardgroupID != "mcg-target" {
		t.Fatalf("ListFrontsByMasterCardgroupTx ID = %q, want mcg-target", cards.listCardgroupID)
	}
	if cards.deleteCardgroupID != "mcg-target" {
		t.Fatalf("DeleteByMasterCardgroupAndFrontsTx ID = %q, want mcg-target", cards.deleteCardgroupID)
	}
	if len(cards.deletedFronts) != 1 || cards.deletedFronts[0] != "stale" {
		t.Fatalf("deleted fronts = %v, want [stale]", cards.deletedFronts)
	}
	if *txCalls != 1 {
		t.Fatalf("tx calls = %d, want 1", *txCalls)
	}
}

func TestMasterNotionSyncUsecase_DuplicateFrontLastWins(t *testing.T) {
	t.Parallel()

	fetcher := &stubNotionFetcher{pages: []notion.Page{
		{ID: "page-1", Text: "apple " + uniqueBack(1) + "\n"},
		{ID: "page-2", Text: "apple " + uniqueBack(2) + "\n"},
	}}
	cardgroups := &mockMasterCardgroupRepo{cg: &domain.MasterCardgroup{ID: "mcg-target"}}
	cards := &mockMasterCardRepo{upsertResult: repository.UpsertManyTxResult{Inserted: 1}}
	tx, txCalls := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, newTestLogger())

	out, err := uc.Sync(context.Background(), SyncToMasterInput{
		PageIDs:             []string{"page-1", "page-2"},
		MasterCardgroupName: "English",
	})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if len(out.Parsed) != 1 {
		t.Fatalf("Parsed len = %d, want 1", len(out.Parsed))
	}
	if out.Parsed[0].SourcePageID != "page-2" {
		t.Fatalf("SourcePageID = %q, want page-2", out.Parsed[0].SourcePageID)
	}
	if len(out.ParseErrors) != 1 {
		t.Fatalf("ParseErrors len = %d, want duplicate warning", len(out.ParseErrors))
	}
	pe := out.ParseErrors[0]
	if pe.Front != "apple" {
		t.Fatalf("ParseErrors[0].Front = %q, want %q", pe.Front, "apple")
	}
	if pe.Back != uniqueBack(1) {
		t.Fatalf("ParseErrors[0].Back = %q, want %q (the dropped row's back)", pe.Back, uniqueBack(1))
	}
	if len(cards.upserted) != 1 || string(cards.upserted[0].Back) != uniqueBack(2) {
		t.Fatalf("upserted = %+v, want latest back", cards.upserted)
	}
	if cards.upserted[0].Position != 1 {
		t.Fatalf("upserted[0].Position = %d, want 1", cards.upserted[0].Position)
	}
	if cardgroups.calls != 1 {
		t.Fatalf("LockAndFindByNameTx calls = %d, want 1", cardgroups.calls)
	}
	if cards.upsertCalls != 1 {
		t.Fatalf("upsertCalls = %d, want 1", cards.upsertCalls)
	}
	if *txCalls != 1 {
		t.Fatalf("txCalls = %d, want 1", *txCalls)
	}
}

func TestMasterNotionSyncUsecase_CaseInsensitivePrune(t *testing.T) {
	t.Parallel()

	// The citext upsert treats fronts that differ only in case as the same row.
	fetcher := &stubNotionFetcher{pages: []notion.Page{
		{ID: "page-1", Text: "apple " + uniqueBack(1) + "\n"},
	}}
	cardgroups := &mockMasterCardgroupRepo{cg: &domain.MasterCardgroup{ID: "mcg-target"}}
	cards := &mockMasterCardRepo{
		existingFronts: []string{"Apple", "stale"},
		upsertResult:   repository.UpsertManyTxResult{Updated: 1},
	}
	tx, _ := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, newTestLogger())

	_, err := uc.Sync(context.Background(), SyncToMasterInput{
		PageIDs:             []string{"page-1"},
		MasterCardgroupName: "English",
	})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if len(cards.deletedFronts) != 1 || cards.deletedFronts[0] != "stale" {
		t.Fatalf("deleted fronts = %v, want [stale] (Apple matched case-insensitively)",
			cards.deletedFronts)
	}
}

func TestMasterNotionSyncUsecase_InputValidation(t *testing.T) {
	t.Parallel()

	t.Run("empty page ids", func(t *testing.T) {
		t.Parallel()
		uc := newMasterValidationUsecase()
		_, err := uc.Sync(context.Background(), SyncToMasterInput{
			PageIDs:             []string{"", "  "},
			MasterCardgroupName: "English",
		})
		if !errors.Is(err, ErrNotionSyncInvalidInput) {
			t.Fatalf("err = %v, want ErrNotionSyncInvalidInput", err)
		}
	})

	t.Run("empty cardgroup name", func(t *testing.T) {
		t.Parallel()
		uc := newMasterValidationUsecase()
		_, err := uc.Sync(context.Background(), SyncToMasterInput{
			PageIDs:             []string{"page-1"},
			MasterCardgroupName: " ",
		})
		if !errors.Is(err, ErrNotionSyncInvalidInput) {
			t.Fatalf("err = %v, want ErrNotionSyncInvalidInput", err)
		}
		var v *ucerr.ValidationError
		if !errors.As(err, &v) {
			t.Fatalf("err chain has no *ucerr.ValidationError, got %v", err)
		}
		if v.Field != "name" {
			t.Fatalf("ValidationError.Field = %q, want %q", v.Field, "name")
		}
		if v.Message != "name is required" {
			t.Fatalf("ValidationError.Message = %q, want %q", v.Message, "name is required")
		}
	})

	t.Run("over-cap cardgroup name", func(t *testing.T) {
		t.Parallel()
		uc := newMasterValidationUsecase()
		overCap := strings.Repeat("a", domain.CardgroupNameMax+1)
		_, err := uc.Sync(context.Background(), SyncToMasterInput{
			PageIDs:             []string{"page-1"},
			MasterCardgroupName: overCap,
		})
		if !errors.Is(err, ErrNotionSyncInvalidInput) {
			t.Fatalf("err = %v, want ErrNotionSyncInvalidInput", err)
		}
		var v *ucerr.ValidationError
		if !errors.As(err, &v) {
			t.Fatalf("err chain has no *ucerr.ValidationError, got %v", err)
		}
		if v.Field != "name" {
			t.Fatalf("ValidationError.Field = %q, want %q", v.Field, "name")
		}
		wantSubstr := fmt.Sprintf("%d", domain.CardgroupNameMax)
		if !strings.Contains(v.Message, wantSubstr) {
			t.Fatalf("ValidationError.Message = %q, want it to contain cap %q", v.Message, wantSubstr)
		}
	})
}

func newMasterValidationUsecase() *MasterNotionSyncUsecase {
	tx, _ := dictTxRunner()
	return NewMasterNotionSyncUsecase(
		&stubNotionFetcher{},
		&mockMasterCardgroupRepo{},
		&mockMasterCardRepo{},
		tx,
		newTestLogger(),
	)
}

func TestMasterNotionSyncUsecase_SoftParseFailure(t *testing.T) {
	t.Parallel()

	fetcher := &stubNotionFetcher{pages: []notion.Page{
		{ID: "page-1", Text: "@\n"},
	}}
	cardgroups := &mockMasterCardgroupRepo{}
	cards := &mockMasterCardRepo{}
	tx, txCalls := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, newTestLogger())

	out, err := uc.Sync(context.Background(), SyncToMasterInput{
		PageIDs:             []string{"page-1"},
		MasterCardgroupName: "English",
	})
	require.NoError(t, err)
	require.Equal(t, []NotionKeptPage{{PageID: "page-1", Reason: NotionKeptPageNoCards}}, out.KeptPages)
	require.Len(t, out.ParseErrors, 1)
	if cardgroups.calls != 0 {
		t.Fatalf("LockAndFindByNameTx calls = %d, want 0 (persistence must be skipped)", cardgroups.calls)
	}
	if cards.upsertCalls != 0 || *txCalls != 0 {
		t.Fatalf("persistence ran: upserts=%d tx=%d, want all zero", cards.upsertCalls, *txCalls)
	}
}

func TestMasterNotionSyncUsecase_MixedSkipAndLexerErrorIsNotSkipOnly(t *testing.T) {
	t.Parallel()

	fetcher := &stubNotionFetcher{pages: []notion.Page{
		{ID: "page-1", Text: "orphan\n@\n"},
	}}
	cardgroups := &mockMasterCardgroupRepo{}
	cards := &mockMasterCardRepo{}
	tx, txCalls := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, newTestLogger())

	out, err := uc.Sync(context.Background(), SyncToMasterInput{
		PageIDs:             []string{"page-1"},
		MasterCardgroupName: "English",
	})
	require.NoError(t, err)
	require.Equal(t, []NotionKeptPage{{PageID: "page-1", Reason: NotionKeptPageNoCards}}, out.KeptPages)
	require.Len(t, out.ParseErrors, 2)
	if cardgroups.calls != 0 {
		t.Fatalf("LockAndFindByNameTx calls = %d, want 0 (persistence must be skipped)", cardgroups.calls)
	}
	if cards.upsertCalls != 0 || cards.listCalls != 0 || cards.deleteCalls != 0 {
		t.Fatalf("card repo calls (upsert=%d list=%d delete=%d), want all zero",
			cards.upsertCalls, cards.listCalls, cards.deleteCalls)
	}
	if *txCalls != 0 {
		t.Fatalf("tx calls = %d, want 0", *txCalls)
	}
}

func TestMasterNotionSyncUsecase_OverSizePageIsHardErrorAndSiblingStillSyncs(t *testing.T) {
	t.Parallel()

	fetcher := &stubNotionFetcher{pages: []notion.Page{
		{ID: "page-oversize", Text: overCapPayload()},
		{ID: "page-ok", Text: "apple " + uniqueBack(1) + "\n"},
	}}
	cardgroups := &mockMasterCardgroupRepo{cg: &domain.MasterCardgroup{ID: "mcg-target"}}
	cards := &mockMasterCardRepo{upsertResult: repository.UpsertManyTxResult{Inserted: 1}}
	tx, txCalls := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, newTestLogger())

	out, err := uc.Sync(context.Background(), SyncToMasterInput{
		PageIDs:             []string{"page-oversize", "page-ok"},
		MasterCardgroupName: "English",
	})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if len(out.ParseErrors) != 2 {
		t.Fatalf("ParseErrors = %+v, want the over-size entry plus the prune-deferral diagnostic", out.ParseErrors)
	}
	got := out.ParseErrors[0]
	if got.Line != 0 || got.Kind != CardImportErrKindHard || got.Message != oversizeMessage() {
		t.Fatalf("ParseErrors[0] = %+v, want {Line: 0, Kind: %s, Message: %q}",
			got, CardImportErrKindHard, oversizeMessage())
	}
	deferral := out.ParseErrors[1]
	if deferral.Line != 0 || deferral.Kind != CardImportErrKindHard || deferral.Message != pruneDeferredMessage(1) {
		t.Fatalf("ParseErrors[1] = %+v, want {Line: 0, Kind: %s, Message: %q}",
			deferral, CardImportErrKindHard, pruneDeferredMessage(1))
	}
	if len(out.Parsed) != 1 || out.Parsed[0].SourcePageID != "page-ok" {
		t.Fatalf("Parsed = %+v, want exactly one row sourced from page-ok", out.Parsed)
	}
	if len(cards.upserted) != 1 || cards.upserted[0].Front != "apple" {
		t.Fatalf("upserted = %+v, want the single apple card from page-ok", cards.upserted)
	}
	if out.Deleted != 0 {
		t.Fatalf("out.Deleted = %d, want 0 (prune deferred)", out.Deleted)
	}
	if cards.listCalls != 0 || cards.deleteCalls != 0 {
		t.Fatalf("prune ran: list=%d delete=%d, want both zero", cards.listCalls, cards.deleteCalls)
	}
	if len(cards.deletedFronts) != 0 {
		t.Fatalf("deletedFronts = %v, want none (prune deferred)", cards.deletedFronts)
	}
	if *txCalls != 1 {
		t.Fatalf("tx calls = %d, want 1", *txCalls)
	}
}

func pruneDeferredMessage(skippedPages int) string {
	return fmt.Sprintf("stale-card pruning deferred: %d page(s) skipped; deletion resumes on the next fully-parsed sync", skippedPages)
}

func TestMasterNotionSyncUsecase_SkippedPageDefersPrune(t *testing.T) {
	t.Parallel()

	fetcher := &stubNotionFetcher{pages: []notion.Page{
		{ID: "page-oversize", Text: overCapPayload()},
		{ID: "page-ok", Text: "apple " + uniqueBack(1) + "\n"},
	}}
	cardgroups := &mockMasterCardgroupRepo{cg: &domain.MasterCardgroup{ID: "mcg-target"}}
	// Pruning with an incomplete keep-set would delete cards from the skipped page.
	cards := &mockMasterCardRepo{
		existingFronts: []string{"apple", "stale-from-skipped"},
		upsertResult:   repository.UpsertManyTxResult{Updated: 1},
	}
	tx, txCalls := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, newTestLogger())

	out, err := uc.Sync(context.Background(), SyncToMasterInput{
		PageIDs:             []string{"page-oversize", "page-ok"},
		MasterCardgroupName: "English",
	})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	require.Equal(t, []NotionKeptPage{{PageID: "page-oversize", Reason: NotionKeptPageOversize}}, out.KeptPages)

	if cards.upsertCalls != 1 {
		t.Fatalf("upsert calls = %d, want 1 (surviving page still syncs)", cards.upsertCalls)
	}
	if len(cards.upserted) != 1 || cards.upserted[0].Front.String() != "apple" {
		t.Fatalf("upserted = %+v, want the single apple card from page-ok", cards.upserted)
	}
	if cards.deleteCalls != 0 {
		t.Fatalf("delete calls = %d, want 0 (prune must be deferred)", cards.deleteCalls)
	}
	if len(cards.deletedFronts) != 0 {
		t.Fatalf("deletedFronts = %v, want none (stale-from-skipped must survive)", cards.deletedFronts)
	}
	if out.Deleted != 0 {
		t.Fatalf("out.Deleted = %d, want 0", out.Deleted)
	}
	found := false
	for _, e := range out.ParseErrors {
		if e.Message == pruneDeferredMessage(1) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("ParseErrors = %+v, want the prune-deferral diagnostic %q",
			out.ParseErrors, pruneDeferredMessage(1))
	}
	if *txCalls != 1 {
		t.Fatalf("tx calls = %d, want 1", *txCalls)
	}
}

func TestMasterNotionSyncUsecase_ZeroCardPageDefersPrune(t *testing.T) {
	t.Parallel()

	out := syncWithUnusableNotionPages(t, notion.Page{ID: "B", Text: "orphan\n"})
	require.Equal(t, []NotionKeptPage{{PageID: "B", Reason: NotionKeptPageNoCards}}, out.KeptPages)
	errs := out.ParseErrors
	if len(errs) != 3 || errs[0].Kind != CardImportErrKindFrontOnly {
		t.Fatalf("ParseErrors = %+v, want a front-only diagnostic followed by two pruning diagnostics", errs)
	}
	assertZeroCardPruneDiagnostics(t, errs[1:], 1)
}

func TestMasterNotionSyncUsecase_EmptyTextPageDefersPrune(t *testing.T) {
	t.Parallel()

	out := syncWithUnusableNotionPages(t, notion.Page{ID: "B", Text: ""})
	require.Equal(t, []NotionKeptPage{{PageID: "B", Reason: NotionKeptPageNoCards}}, out.KeptPages)
	errs := out.ParseErrors
	want := CardImportError{Line: 1, Kind: CardImportErrKindHard, Message: "empty payload"}
	if len(errs) != 3 || errs[0] != want {
		t.Fatalf("ParseErrors = %+v, want %+v followed by two pruning diagnostics", errs, want)
	}
	assertZeroCardPruneDiagnostics(t, errs[1:], 1)
}

func TestMasterNotionSyncUsecase_OversizePageAndZeroCardPage_CountedOnce(t *testing.T) {
	t.Parallel()

	out := syncWithUnusableNotionPages(t,
		notion.Page{ID: "oversize", Text: overCapPayload()},
		notion.Page{ID: "B", Text: "orphan\n"},
	)
	require.Equal(t, []NotionKeptPage{{PageID: "oversize", Reason: NotionKeptPageOversize}, {PageID: "B", Reason: NotionKeptPageNoCards}}, out.KeptPages)
	errs := out.ParseErrors
	if len(errs) != 4 || errs[0].Message != oversizeMessage() || errs[1].Kind != CardImportErrKindFrontOnly {
		t.Fatalf("ParseErrors = %+v, want oversize and front-only diagnostics followed by two pruning diagnostics", errs)
	}
	assertZeroCardPruneDiagnostics(t, errs[2:], 2)
}

func TestMasterNotionSyncUsecase_SinglePageSkipOnly_NoZeroCardWarning(t *testing.T) {
	t.Parallel()

	fetcher := &stubNotionFetcher{pages: []notion.Page{{ID: "B", Text: "orphan\n"}}}
	cardgroups := &mockMasterCardgroupRepo{}
	cards := &mockMasterCardRepo{}
	tx, txCalls := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, newTestLogger())

	out, err := uc.Sync(context.Background(), SyncToMasterInput{
		PageIDs:             []string{"B"},
		MasterCardgroupName: "English",
	})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	require.Equal(t, []NotionKeptPage{{PageID: "B", Reason: NotionKeptPageNoCards}}, out.KeptPages)
	if len(out.ParseErrors) != 1 || out.ParseErrors[0].Kind != CardImportErrKindFrontOnly {
		t.Fatalf("ParseErrors = %+v, want only a front-only diagnostic", out.ParseErrors)
	}
	if cardgroups.calls != 0 || *txCalls != 0 || cards.upsertCalls != 0 || cards.listCalls != 0 || cards.deleteCalls != 0 {
		t.Fatalf("persistence ran: cardgroups=%d tx=%d upserts=%d lists=%d deletes=%d",
			cardgroups.calls, *txCalls, cards.upsertCalls, cards.listCalls, cards.deleteCalls)
	}
}

func TestParseNotionPages_ReportsZeroCardPages(t *testing.T) {
	t.Parallel()

	pages := []notion.Page{
		{ID: "Z", Text: "orphan\n"},
		{ID: "oversize", Text: overCapPayload()},
		{ID: "A", Text: "apple " + uniqueBack(1) + "\n"},
		{ID: "B", Text: ""},
	}
	_, _, unreadable, err := parseNotionPages(pages)
	require.NoError(t, err)
	require.Equal(t, []NotionKeptPage{
		{PageID: "Z", Reason: NotionKeptPageNoCards},
		{PageID: "oversize", Reason: NotionKeptPageOversize},
		{PageID: "B", Reason: NotionKeptPageNoCards},
	}, unreadable)
}

func TestMasterNotionSyncUsecase_PageWithAllRowsRejectedKeepsItsCards(t *testing.T) {
	t.Parallel()
	back := jpRunes(domain.CardTextMax + 1)
	out := syncWithUnusableNotionPages(t, notion.Page{ID: "B", Text: "banana " + back + "\npear " + back + "\n"})
	require.Equal(t, []NotionKeptPage{{PageID: "B", Reason: NotionKeptPageAllRowsRejected}}, out.KeptPages)
	require.Equal(t, []CardImportError{{Kind: CardImportErrKindHard, Message: pruneDeferredMessage(1)}}, out.ParseErrors)
}

func TestMasterNotionSyncUsecase_NoValidCardsAcrossPages(t *testing.T) {
	t.Parallel()
	fetcher := &stubNotionFetcher{pages: []notion.Page{
		{ID: "A", Text: "apple " + jpRunes(domain.CardTextMax+1) + "\n"},
		{ID: "B", Text: "orphan\n"},
	}}
	groups := &mockMasterCardgroupRepo{}
	cards := &mockMasterCardRepo{}
	tx, calls := dictTxRunner()
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	uc := NewMasterNotionSyncUsecase(fetcher, groups, cards, tx, logger)
	out, err := uc.Sync(context.Background(), SyncToMasterInput{PageIDs: []string{"A", "B"}, MasterCardgroupName: "English"})
	require.NoError(t, err)
	require.Equal(t, 1, groups.calls)
	require.Empty(t, out.CardgroupID)
	require.Equal(t, []NotionKeptPage{
		{PageID: "B", Reason: NotionKeptPageNoCards},
		{PageID: "A", Reason: NotionKeptPageAllRowsRejected},
	}, out.KeptPages)
	require.Len(t, out.ParseErrors, 1)
	require.Equal(t, CardImportErrKindFrontOnly, out.ParseErrors[0].Kind)
	require.Equal(t, 1, *calls)
	require.Zero(t, groups.createCalls)
	require.Empty(t, out.Parsed)
	require.Zero(t, cards.upsertCalls)
	require.Zero(t, cards.listCalls)
	require.Zero(t, cards.deleteCalls)
	assertNoCardWarning(t, buf.Bytes(), 2)
}

func TestMasterNotionSyncUsecase_PartlyRejectedPageIsNotKept(t *testing.T) {
	t.Parallel()
	fetcher := &stubNotionFetcher{pages: []notion.Page{
		{ID: "A", Text: "apple " + uniqueBack(1) + "\n"},
		{ID: "B", Text: "banana " + jpRunes(domain.CardTextMax+1) + "\npear " + uniqueBack(2) + "\n"},
	}}
	cards := &mockMasterCardRepo{existingFronts: []string{"apple", "banana", "pear"}}
	tx, _ := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, &mockMasterCardgroupRepo{}, cards, tx, newTestLogger())
	out, err := uc.Sync(context.Background(), SyncToMasterInput{PageIDs: []string{"A", "B"}, MasterCardgroupName: "English"})
	require.NoError(t, err)
	require.Empty(t, out.KeptPages)
	require.Len(t, cards.upserted, 2)
	require.Equal(t, "pear", cards.upserted[1].Front.String())
	require.Equal(t, 1, cards.deleteCalls)
	require.Equal(t, []string{"banana"}, cards.deletedFronts)
}

func syncWithUnusableNotionPages(t *testing.T, unusablePages ...notion.Page) MasterNotionSyncOutput {
	t.Helper()

	pages := append([]notion.Page{{ID: "A", Text: "apple " + uniqueBack(1) + "\n"}}, unusablePages...)
	pageIDs := make([]string, 0, len(pages))
	for _, page := range pages {
		pageIDs = append(pageIDs, page.ID)
	}
	fetcher := &stubNotionFetcher{pages: pages}
	cardgroups := &mockMasterCardgroupRepo{cg: &domain.MasterCardgroup{ID: "mcg-target"}}
	cards := &mockMasterCardRepo{
		existingFronts: []string{"apple", "stale-from-zero-card"},
		upsertResult:   repository.UpsertManyTxResult{Updated: 1},
	}
	tx, _ := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, newTestLogger())

	out, err := uc.Sync(context.Background(), SyncToMasterInput{
		PageIDs:             pageIDs,
		MasterCardgroupName: "English",
	})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if cards.listCalls != 0 || cards.deleteCalls != 0 || out.Deleted != 0 {
		t.Fatalf("pruning ran: lists=%d deletes=%d deleted=%d, want all zero to keep stale-from-zero-card",
			cards.listCalls, cards.deleteCalls, out.Deleted)
	}
	if cards.upsertCalls != 1 || len(cards.upserted) != 1 || cards.upserted[0].Front.String() != "apple" || out.Updated != 1 {
		t.Fatalf("upsert calls = %d, upserted = %+v, updated = %d, want one apple card updated",
			cards.upsertCalls, cards.upserted, out.Updated)
	}
	return out
}

func assertZeroCardPruneDiagnostics(t *testing.T, errs []CardImportError, skippedPages int) {
	t.Helper()

	wantWarning := CardImportError{
		Line:    0,
		Kind:    CardImportErrKindHard,
		Message: "page B produced no cards; its existing cards are kept until it parses again",
	}
	wantDeferral := CardImportError{Line: 0, Kind: CardImportErrKindHard, Message: pruneDeferredMessage(skippedPages)}
	if len(errs) != 2 || errs[0] != wantWarning || errs[1] != wantDeferral {
		t.Fatalf("pruning diagnostics = %+v, want [%+v %+v]", errs, wantWarning, wantDeferral)
	}
}

func TestMasterNotionSyncUsecase_PruneDeferredLogFields(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	fetcher := &stubNotionFetcher{pages: []notion.Page{
		{ID: "page-oversize", Text: overCapPayload()},
		{ID: "page-ok", Text: "apple " + uniqueBack(1) + "\n"},
	}}
	cardgroups := &mockMasterCardgroupRepo{cg: &domain.MasterCardgroup{ID: "mcg-target"}}
	cards := &mockMasterCardRepo{}
	tx, _ := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, logger)

	out, err := uc.Sync(context.Background(), SyncToMasterInput{
		PageIDs:             []string{"page-oversize", "page-ok"},
		MasterCardgroupName: "English",
	})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	require.Equal(t, []NotionKeptPage{{PageID: "page-oversize", Reason: NotionKeptPageOversize}}, out.KeptPages)

	var deferRec map[string]any
	for _, rec := range decodeJSONRecords(t, buf.Bytes()) {
		if rec["msg"] == "notion sync: stale-card prune deferred" {
			deferRec = rec
			break
		}
	}
	if deferRec == nil {
		t.Fatalf("no warn record with msg %q found in log output:\n%s",
			"notion sync: stale-card prune deferred", buf.String())
	}
	if deferRec["cardgroup_id"] != "mcg-target" {
		t.Errorf("cardgroup_id = %v, want %q", deferRec["cardgroup_id"], "mcg-target")
	}
	if sp, ok := deferRec["skipped_pages"].(float64); !ok || int(sp) != 1 {
		t.Errorf("skipped_pages = %v (%T), want 1", deferRec["skipped_pages"], deferRec["skipped_pages"])
	}
}

func TestNewMasterNotionSyncUsecase_NilDepPanics(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		fetcher    notion.Fetcher
		cardgroups NotionSyncMasterCardgroupRepository
		cards      NotionSyncMasterCardRepository
	}{
		{name: "nil fetcher", fetcher: nil, cardgroups: &mockMasterCardgroupRepo{}, cards: &mockMasterCardRepo{}},
		{name: "nil master cardgroup repo", fetcher: &stubNotionFetcher{}, cardgroups: nil, cards: &mockMasterCardRepo{}},
		{name: "nil master card repo", fetcher: &stubNotionFetcher{}, cardgroups: &mockMasterCardgroupRepo{}, cards: nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			defer func() {
				if r := recover(); r == nil {
					t.Fatal("expected panic on nil dependency")
				}
			}()
			NewMasterNotionSyncUsecase(tc.fetcher, tc.cardgroups, tc.cards, nil, newTestLogger())
		})
	}
}

func TestMasterNotionSyncUsecase_LoneFrontDoesNotOverwriteExistingBack(t *testing.T) {
	t.Parallel()

	fetcher := &stubNotionFetcher{pages: []notion.Page{
		{ID: "page-1", Text: "apple\n"},
	}}
	cardgroups := &mockMasterCardgroupRepo{cg: &domain.MasterCardgroup{ID: "mcg-target"}}
	cards := &mockMasterCardRepo{existingFronts: []string{"apple"}}
	tx, txCalls := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, newTestLogger())

	out, err := uc.Sync(context.Background(), SyncToMasterInput{
		PageIDs:             []string{"page-1"},
		MasterCardgroupName: "English",
	})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if len(out.ParseErrors) != 1 {
		t.Fatalf("ParseErrors len = %d, want 1", len(out.ParseErrors))
	}
	if out.ParseErrors[0].Line != 1 {
		t.Fatalf("ParseErrors[0].Line = %d, want 1", out.ParseErrors[0].Line)
	}
	if out.ParseErrors[0].Message != "skipped: front-only line (no definition)" {
		t.Fatalf("ParseErrors[0].Message = %q, want skipped front-only line", out.ParseErrors[0].Message)
	}
	if len(cards.upserted) != 0 {
		t.Fatalf("upserted = %+v, want no cards for skipped lone front", cards.upserted)
	}
	if cards.upsertCalls != 0 || cards.listCalls != 0 || cards.deleteCalls != 0 || *txCalls != 0 {
		t.Fatalf("persistence ran: upserts=%d list=%d deletes=%d tx=%d, want all zero",
			cards.upsertCalls, cards.listCalls, cards.deleteCalls, *txCalls)
	}
	if cardgroups.calls != 0 {
		t.Fatalf("LockAndFindByNameTx calls = %d, want 0 (skip-only sync must not create or mutate cardgroups)", cardgroups.calls)
	}
}

func TestMasterNotionSyncUsecase_FetchErrorSkipsPersistence(t *testing.T) {
	t.Parallel()

	boom := errors.New("notion down")
	fetcher := &stubNotionFetcher{err: boom}
	cardgroups := &mockMasterCardgroupRepo{}
	cards := &mockMasterCardRepo{}
	tx, txCalls := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, newTestLogger())

	_, err := uc.Sync(context.Background(), SyncToMasterInput{
		PageIDs:             []string{"page-1"},
		MasterCardgroupName: "English",
	})
	if !errors.Is(err, ErrNotionSyncFetch) || !errors.Is(err, boom) {
		t.Fatalf("err = %v, want fetch + boom", err)
	}
	if cardgroups.calls != 0 || cards.upsertCalls != 0 || *txCalls != 0 {
		t.Fatalf("persistence ran: cardgroups=%d upserts=%d tx=%d", cardgroups.calls, cards.upsertCalls, *txCalls)
	}
}

func TestMasterNotionSyncUsecase_PersistError(t *testing.T) {
	t.Parallel()

	boom := errors.New("db down")
	fetcher := &stubNotionFetcher{pages: []notion.Page{{ID: "page-1", Text: "apple " + uniqueBack(1) + "\n"}}}
	cardgroups := &mockMasterCardgroupRepo{cg: &domain.MasterCardgroup{ID: "mcg-target"}}
	cards := &mockMasterCardRepo{upsertErr: boom}
	tx, _ := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, newTestLogger())

	_, err := uc.Sync(context.Background(), SyncToMasterInput{
		PageIDs:             []string{"page-1"},
		MasterCardgroupName: "English",
	})
	if !errors.Is(err, ErrNotionSyncPersist) || !errors.Is(err, boom) {
		t.Fatalf("err = %v, want persist + boom", err)
	}
}

func TestMasterNotionSyncUsecase_CardgroupLookupError(t *testing.T) {
	t.Parallel()

	dbErr := errors.New("db error")
	fetcher := &stubNotionFetcher{pages: []notion.Page{
		{ID: "page-1", Text: "apple " + uniqueBack(1) + "\n"},
	}}
	cardgroups := &mockMasterCardgroupRepo{err: dbErr}
	cards := &mockMasterCardRepo{}
	tx, txCalls := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, newTestLogger())

	_, err := uc.Sync(context.Background(), SyncToMasterInput{
		PageIDs:             []string{"page-1"},
		MasterCardgroupName: "English",
	})
	if !errors.Is(err, ErrNotionSyncPersist) {
		t.Fatalf("err = %v, want ErrNotionSyncPersist", err)
	}
	if !errors.Is(err, dbErr) {
		t.Fatalf("err = %v, want wrapped db error", err)
	}
	if !strings.Contains(err.Error(), "db error") {
		t.Fatalf("err.Error() = %q, want it to contain \"db error\"", err.Error())
	}
	require.Equal(t, 1, *txCalls)
	require.Zero(t, cardgroups.createCalls)
	if cards.upsertCalls != 0 || cards.listCalls != 0 || cards.deleteCalls != 0 {
		t.Fatalf("card repo calls (upsert=%d list=%d delete=%d), want all zero",
			cards.upsertCalls, cards.listCalls, cards.deleteCalls)
	}
}

func TestMasterNotionSyncUsecase_CreateDeckError(t *testing.T) {
	t.Parallel()
	dbErr := errors.New("create failed")
	fetcher := &stubNotionFetcher{pages: []notion.Page{{ID: "A", Text: "apple " + uniqueBack(1)}}}
	groups := &mockMasterCardgroupRepo{createErr: dbErr}
	cards := &mockMasterCardRepo{}
	tx, _ := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, groups, cards, tx, newTestLogger())

	_, err := uc.Sync(context.Background(), SyncToMasterInput{PageIDs: []string{"A"}, MasterCardgroupName: "English"})
	require.ErrorIs(t, err, ErrNotionSyncPersist)
	require.ErrorIs(t, err, dbErr)
	require.Equal(t, 1, groups.createCalls)
	require.Zero(t, cards.upsertCalls)
}

func TestMasterNotionSyncUsecase_ListFrontsError(t *testing.T) {
	t.Parallel()

	listErr := errors.New("list error")
	fetcher := &stubNotionFetcher{pages: []notion.Page{
		{ID: "page-1", Text: "apple " + uniqueBack(1) + "\n"},
	}}
	cardgroups := &mockMasterCardgroupRepo{cg: &domain.MasterCardgroup{ID: "mcg-target"}}
	cards := &mockMasterCardRepo{listErr: listErr}
	tx, txCalls := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, newTestLogger())

	_, err := uc.Sync(context.Background(), SyncToMasterInput{
		PageIDs:             []string{"page-1"},
		MasterCardgroupName: "English",
	})
	if !errors.Is(err, ErrNotionSyncPersist) {
		t.Fatalf("err = %v, want ErrNotionSyncPersist", err)
	}
	if !errors.Is(err, listErr) {
		t.Fatalf("err = %v, want wrapped list error", err)
	}
	if !strings.Contains(err.Error(), "list error") {
		t.Fatalf("err.Error() = %q, want it to contain \"list error\"", err.Error())
	}
	if *txCalls != 1 {
		t.Fatalf("tx calls = %d, want 1", *txCalls)
	}
	if cards.upsertCalls != 1 {
		t.Fatalf("upsert calls = %d, want 1", cards.upsertCalls)
	}
	if cards.deleteCalls != 0 {
		t.Fatalf("delete calls = %d, want 0 (must not be reached after list error)", cards.deleteCalls)
	}
}

func TestMasterNotionSyncUsecase_SkipOnlyLogFields(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	fetcher := &stubNotionFetcher{pages: []notion.Page{
		{ID: "page-1", Text: "apple\n"},
	}}
	cardgroups := &mockMasterCardgroupRepo{}
	cards := &mockMasterCardRepo{}
	tx, txCalls := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, logger)

	out, err := uc.Sync(context.Background(), SyncToMasterInput{
		PageIDs:             []string{"page-1"},
		MasterCardgroupName: "English",
	})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if len(out.ParseErrors) != 1 {
		t.Fatalf("ParseErrors len = %d, want 1", len(out.ParseErrors))
	}
	if cardgroups.calls != 0 || cards.upsertCalls != 0 || *txCalls != 0 {
		t.Fatalf("persistence ran: cardgroups=%d upserts=%d tx=%d, want all zero",
			cardgroups.calls, cards.upsertCalls, *txCalls)
	}

	require.Equal(t, []NotionKeptPage{{PageID: "page-1", Reason: NotionKeptPageNoCards}}, out.KeptPages)
	require.Zero(t, cards.listCalls)
	require.Zero(t, cards.deleteCalls)
	require.Equal(t, 1, out.ParseErrors[0].Line)
	require.Equal(t, CardImportErrKindFrontOnly, out.ParseErrors[0].Kind)
	require.Equal(t, "apple", out.ParseErrors[0].Snippet)
	assertNoCardWarning(t, buf.Bytes(), 1)
}

func assertNoCardWarning(t *testing.T, logs []byte, count int) {
	t.Helper()
	var warnings int
	for _, rec := range decodeJSONRecords(t, logs) {
		if rec["msg"] == "notion sync: no card to persist, official cards kept" {
			require.Equal(t, "WARN", rec["level"])
			require.Equal(t, float64(count), rec["kept_pages"])
			require.NotContains(t, rec, "cardgroup_id")
			warnings++
		}
	}
	require.Equal(t, 1, warnings)
}

func TestMasterNotionSyncUsecase_WarnBranchLogFields(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	fetcher := &stubNotionFetcher{pages: []notion.Page{
		{ID: "page-1", Text: "@broken\n"},
	}}
	cardgroups := &mockMasterCardgroupRepo{}
	cards := &mockMasterCardRepo{}
	tx, txCalls := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, logger)

	out, err := uc.Sync(context.Background(), SyncToMasterInput{
		PageIDs:             []string{"page-1"},
		MasterCardgroupName: "English",
	})
	require.NoError(t, err)
	require.Len(t, out.ParseErrors, 1)
	if cardgroups.calls != 0 || cards.upsertCalls != 0 || *txCalls != 0 {
		t.Fatalf("persistence ran: cardgroups=%d upserts=%d tx=%d, want all zero",
			cardgroups.calls, cards.upsertCalls, *txCalls)
	}

	require.Equal(t, []NotionKeptPage{{PageID: "page-1", Reason: NotionKeptPageNoCards}}, out.KeptPages)
	require.Zero(t, cards.listCalls)
	require.Zero(t, cards.deleteCalls)
	require.Equal(t, 1, out.ParseErrors[0].Line)
	require.Equal(t, CardImportErrKindUnrecognized, out.ParseErrors[0].Kind)
	require.Equal(t, "@broken", out.ParseErrors[0].Snippet)
	assertNoCardWarning(t, buf.Bytes(), 1)
}

func TestMasterNotionSyncUsecase_SkippedRowWarnFields(t *testing.T) {
	overLongBack := jpRunes(domain.CardTextMax + 1)
	fetcher := &stubNotionFetcher{pages: []notion.Page{
		{ID: "page-1", Text: "apple " + uniqueBack(1) +
			"\nbanana " + overLongBack +
			"\ncarrot " + overLongBack + "\n"},
	}}
	cardgroups := &mockMasterCardgroupRepo{cg: &domain.MasterCardgroup{ID: "mcg-target"}}
	cards := &mockMasterCardRepo{}
	tx, _ := dictTxRunner()
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, logger)

	if _, err := uc.Sync(context.Background(), SyncToMasterInput{
		PageIDs:             []string{"page-1"},
		MasterCardgroupName: "English",
	}); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	type skip struct {
		position int
		field    string
	}
	got := make(map[skip]bool)
	warnCount := 0
	for _, rec := range decodeJSONRecords(t, buf.Bytes()) {
		if rec["msg"] != "notion sync: skipping invalid master card row" {
			continue
		}
		warnCount++
		if rec["cardgroupID"] != "mcg-target" {
			t.Errorf("cardgroupID = %v, want %q", rec["cardgroupID"], "mcg-target")
		}
		if rec["reason"] == nil || rec["reason"] == "" {
			t.Errorf("reason is empty for record %v, want the constructor error text", rec)
		}
		pos, ok := rec["position"].(float64)
		if !ok {
			t.Errorf("position = %v (%T), want a number", rec["position"], rec["position"])
		}
		field, _ := rec["field"].(string)
		got[skip{int(pos), field}] = true
	}
	want := []skip{{1, "back"}, {2, "back"}}
	if warnCount != len(want) {
		t.Fatalf("warn records = %d, want %d (log output:\n%s)", warnCount, len(want), buf.String())
	}
	for _, w := range want {
		if !got[w] {
			t.Errorf("missing warn for skipped row position=%d field=%q (got=%v)", w.position, w.field, got)
		}
	}
}

func TestMasterNotionSyncUsecase_DeleteError(t *testing.T) {
	t.Parallel()

	deleteErr := errors.New("delete error")
	fetcher := &stubNotionFetcher{pages: []notion.Page{
		{ID: "page-1", Text: "apple " + uniqueBack(1) + "\n"},
	}}
	cardgroups := &mockMasterCardgroupRepo{cg: &domain.MasterCardgroup{ID: "mcg-target"}}
	cards := &mockMasterCardRepo{existingFronts: []string{"apple", "stale"}, deleteErr: deleteErr}
	tx, txCalls := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, newTestLogger())

	_, err := uc.Sync(context.Background(), SyncToMasterInput{
		PageIDs:             []string{"page-1"},
		MasterCardgroupName: "English",
	})
	if !errors.Is(err, ErrNotionSyncPersist) {
		t.Fatalf("err = %v, want ErrNotionSyncPersist", err)
	}
	if !errors.Is(err, deleteErr) {
		t.Fatalf("err = %v, want wrapped delete error", err)
	}
	if !strings.Contains(err.Error(), "delete error") {
		t.Fatalf("err.Error() = %q, want it to contain \"delete error\"", err.Error())
	}
	if *txCalls != 1 {
		t.Fatalf("tx calls = %d, want 1", *txCalls)
	}
	if cards.upsertCalls != 1 {
		t.Fatalf("upsert calls = %d, want 1", cards.upsertCalls)
	}
	if cards.deleteCalls != 1 {
		t.Fatalf("delete calls = %d, want 1 (the stale front triggers the delete)", cards.deleteCalls)
	}
}

func TestMasterNotionSyncUsecase_OverCapRejected(t *testing.T) {
	t.Parallel()

	const n = cardImportParsedRowCap + 1
	var b strings.Builder
	for i := range n {
		b.WriteString(stringFront("front", i))
		b.WriteString(" ")
		b.WriteString(uniqueBack(i))
		b.WriteString("\n")
	}
	fetcher := &stubNotionFetcher{pages: []notion.Page{{ID: "page-1", Text: b.String()}}}
	cardgroups := &mockMasterCardgroupRepo{}
	cards := &mockMasterCardRepo{}
	tx, txCalls := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, newTestLogger())

	_, err := uc.Sync(context.Background(), SyncToMasterInput{
		PageIDs:             []string{"page-1"},
		MasterCardgroupName: "English",
	})
	if !errors.Is(err, ErrNotionSyncInvalidInput) {
		t.Fatalf("err = %v, want ErrNotionSyncInvalidInput (over-cap payload)", err)
	}
	if cardgroups.calls != 0 {
		t.Fatalf("LockAndFindByNameTx calls = %d, want 0 (cap gate precedes persistence)", cardgroups.calls)
	}
	if cards.upsertCalls != 0 || cards.listCalls != 0 || cards.deleteCalls != 0 {
		t.Fatalf("card repo calls (upsert=%d list=%d delete=%d), want all zero",
			cards.upsertCalls, cards.listCalls, cards.deleteCalls)
	}
	if *txCalls != 0 {
		t.Fatalf("tx calls = %d, want 0 (no tx on over-cap rejection)", *txCalls)
	}
}

func TestMasterNotionSyncUsecase_NoDeletions(t *testing.T) {
	t.Parallel()

	fetcher := &stubNotionFetcher{pages: []notion.Page{
		{ID: "page-1", Text: "apple " + uniqueBack(1) + "\nbanana " + uniqueBack(2) + "\n"},
	}}
	cardgroups := &mockMasterCardgroupRepo{cg: &domain.MasterCardgroup{ID: "mcg-target"}}
	cards := &mockMasterCardRepo{
		existingFronts: []string{"apple", "banana"},
		upsertResult:   repository.UpsertManyTxResult{Updated: 2},
	}
	tx, txCalls := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, newTestLogger())

	out, err := uc.Sync(context.Background(), SyncToMasterInput{
		PageIDs:             []string{"page-1"},
		MasterCardgroupName: "English",
	})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if out.Deleted != 0 {
		t.Fatalf("out.Deleted = %d, want 0 (nothing stale)", out.Deleted)
	}
	if cards.upsertCalls != 1 {
		t.Fatalf("upsert calls = %d, want 1", cards.upsertCalls)
	}
	if cards.deleteCalls != 1 {
		t.Fatalf("delete calls = %d, want 1 (delete is called unconditionally)", cards.deleteCalls)
	}
	if len(cards.deletedFronts) != 0 {
		t.Fatalf("deletedFronts = %v, want empty slice (nothing stale)", cards.deletedFronts)
	}
	if *txCalls != 1 {
		t.Fatalf("tx calls = %d, want 1", *txCalls)
	}
}

// Pruning with an empty keep-set would wipe the master cardgroup.
func TestMasterNotionSyncUsecase_AllRowsFailDomainValidation(t *testing.T) {
	t.Parallel()

	overLongBack := jpRunes(domain.CardTextMax + 1)
	for _, tc := range []struct {
		name   string
		deck   *domain.MasterCardgroup
		wantID string
	}{
		{name: "existing deck", deck: &domain.MasterCardgroup{ID: "mcg-target"}, wantID: "mcg-target"},
		{name: "missing deck"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fetcher := &stubNotionFetcher{pages: []notion.Page{
				{ID: "page-1", Text: "apple " + overLongBack + "\nbanana " + overLongBack + "\n"},
			}}
			cardgroups := &mockMasterCardgroupRepo{cg: tc.deck}
			cards := &mockMasterCardRepo{existingFronts: []string{"apple", "banana"}}
			tx, txCalls := dictTxRunner()
			var buf bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
			uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, logger)

			out, err := uc.Sync(context.Background(), SyncToMasterInput{
				PageIDs:             []string{"page-1"},
				MasterCardgroupName: "English",
			})
			require.NoError(t, err)
			require.Equal(t, []NotionKeptPage{{PageID: "page-1", Reason: NotionKeptPageAllRowsRejected}}, out.KeptPages)
			require.Equal(t, 1, cardgroups.calls)
			require.Equal(t, tc.wantID, out.CardgroupID)
			require.Empty(t, out.ParseErrors)
			assertNoCardWarning(t, buf.Bytes(), 1)
			require.Equal(t, 1, *txCalls)
			require.Zero(t, cardgroups.createCalls)
			require.Zero(t, cards.upsertCalls)
			require.Zero(t, cards.listCalls)
			require.Zero(t, cards.deleteCalls)
			if len(cards.deletedFronts) != 0 {
				t.Fatalf("deletedFronts = %v, want none (existing master cards must survive)", cards.deletedFronts)
			}
			warnCount := 0
			for _, rec := range decodeJSONRecords(t, buf.Bytes()) {
				if rec["msg"] == "notion sync: skipping invalid master card row" {
					require.Equal(t, "WARN", rec["level"])
					warnCount++
				}
			}
			if warnCount != 2 {
				t.Fatalf("per-row skip warns = %d, want 2 (log output:\n%s)", warnCount, buf.String())
			}
		})
	}
}

func TestMasterNotionSyncUsecase_PartiallyInvalidBatchStillPrunes(t *testing.T) {
	t.Parallel()

	overLongBack := jpRunes(domain.CardTextMax + 1)
	fetcher := &stubNotionFetcher{pages: []notion.Page{
		{ID: "page-1", Text: "apple " + uniqueBack(1) + "\nbanana " + overLongBack + "\n"},
	}}
	cardgroups := &mockMasterCardgroupRepo{cg: &domain.MasterCardgroup{ID: "mcg-target"}}
	cards := &mockMasterCardRepo{existingFronts: []string{"apple", "banana"}}
	tx, txCalls := dictTxRunner()
	uc := NewMasterNotionSyncUsecase(fetcher, cardgroups, cards, tx, newTestLogger())

	out, err := uc.Sync(context.Background(), SyncToMasterInput{
		PageIDs:             []string{"page-1"},
		MasterCardgroupName: "English",
	})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if len(cards.upserted) != 1 || cards.upserted[0].Front.String() != "apple" {
		t.Fatalf("upserted = %+v, want only the valid apple row", cards.upserted)
	}
	if len(cards.deletedFronts) != 1 || cards.deletedFronts[0] != "banana" {
		t.Fatalf("deletedFronts = %v, want [banana] (per-row prune is deliberate)", cards.deletedFronts)
	}
	if *txCalls != 1 {
		t.Fatalf("tx calls = %d, want 1", *txCalls)
	}
	if out.CardgroupID != "mcg-target" {
		t.Fatalf("CardgroupID = %q, want mcg-target", out.CardgroupID)
	}
}
