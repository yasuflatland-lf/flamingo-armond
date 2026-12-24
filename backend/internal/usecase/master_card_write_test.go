package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/rotisserie/eris"
	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/textdic"
	"backend/internal/usecase/ucerr"
)

type mockMasterCardWriteRepo struct {
	panicMasterCardRepo
	operations []string
	txs        []repository.Tx
	onLookup   func()

	createErr   error
	createCalls []*domain.MasterCard

	findByFrontResult *domain.MasterCard
	findByFrontErr    error
	findByFrontGroup  string
	findByFrontValue  string

	updateResult *domain.MasterCard
	updateErr    error
	updateID     string
	updatePatch  repository.MasterCardUpdate

	deleteErr    error
	deleteID     string
	deleteCalled bool

	deleteManyResult int64
	deleteManyErr    error
	deleteManyIDs    []domain.MasterCardID
	deleteManyCalled bool

	upsertResult   repository.UpsertManyTxResult
	upsertErr      error
	upsertCaptured []*domain.MasterCard
	upsertCalls    int
}

func (m *mockMasterCardWriteRepo) CreateTx(_ context.Context, tx repository.Tx, c *domain.MasterCard) error {
	m.operations = append(m.operations, "CreateTx")
	m.txs = append(m.txs, tx)
	m.createCalls = append(m.createCalls, c)
	return m.createErr
}

func (m *mockMasterCardWriteRepo) FindByMasterCardgroupAndFront(_ context.Context, masterCardgroupID domain.MasterCardgroupID, front string) (*domain.MasterCard, error) {
	if m.onLookup != nil {
		m.onLookup()
	}
	m.findByFrontGroup = string(masterCardgroupID)
	m.findByFrontValue = front
	if m.findByFrontErr != nil {
		return nil, m.findByFrontErr
	}
	return m.findByFrontResult, nil
}

func (m *mockMasterCardWriteRepo) UpdateTx(_ context.Context, tx repository.Tx, id domain.MasterCardID, patch repository.MasterCardUpdate) (*domain.MasterCard, error) {
	m.operations = append(m.operations, "UpdateTx")
	m.txs = append(m.txs, tx)
	m.updateID = string(id)
	m.updatePatch = patch
	if m.updateErr != nil {
		return nil, m.updateErr
	}
	return m.updateResult, nil
}

func (m *mockMasterCardWriteRepo) DeleteTx(_ context.Context, tx repository.Tx, id domain.MasterCardID) error {
	m.operations = append(m.operations, "DeleteTx")
	m.txs = append(m.txs, tx)
	m.deleteCalled = true
	m.deleteID = string(id)
	return m.deleteErr
}

func (m *mockMasterCardWriteRepo) DeleteManyTx(_ context.Context, tx repository.Tx, ids []domain.MasterCardID) (int64, error) {
	m.operations = append(m.operations, "DeleteManyTx")
	m.txs = append(m.txs, tx)
	m.deleteManyCalled = true
	m.deleteManyIDs = ids
	if m.deleteManyErr != nil {
		return 0, m.deleteManyErr
	}
	return m.deleteManyResult, nil
}

func (m *mockMasterCardWriteRepo) UpsertManyKeepPositionTx(_ context.Context, tx repository.Tx, cards []*domain.MasterCard) (repository.UpsertManyTxResult, error) {
	m.operations = append(m.operations, "UpsertManyKeepPositionTx")
	m.txs = append(m.txs, tx)
	m.upsertCalls++
	for _, c := range cards {
		clone := *c
		m.upsertCaptured = append(m.upsertCaptured, &clone)
	}
	if m.upsertErr != nil {
		return repository.UpsertManyTxResult{}, m.upsertErr
	}
	return m.upsertResult, nil
}

func newMasterCardWriteUC(t *testing.T, mc repository.MasterCardRepository, isAdmin bool) MasterCardUsecase {
	t.Helper()
	return NewMasterCardUsecase(fakeTxRunner(), mc, &mockMasterCardgroupReadRepo{}, newTestAdminGate(isAdmin), newTestLogger())
}

func newMasterCardImportUC(
	t *testing.T,
	mc repository.MasterCardRepository,
	tx repository.TxRunner,
	isAdmin bool,
	process func(string) ([]textdic.ParsedWord, []textdic.ValidationError),
) MasterCardUsecase {
	t.Helper()
	uc := NewMasterCardUsecase(tx, mc, &mockMasterCardgroupReadRepo{}, newTestAdminGate(isAdmin), newTestLogger())
	if process != nil {
		uc.(*masterCardUsecase).processCardImport = process
	}
	return uc
}

func TestMasterCard_CreateMasterCard_NonAdminForbidden(t *testing.T) {
	t.Parallel()
	uc := newMasterCardWriteUC(t, &mockMasterCardWriteRepo{}, false)
	_, err := uc.CreateMasterCard(authedCtx("u1"), CreateMasterCardInput{MasterCardgroupID: masterTestDeckID, Front: "f", Back: "b"})
	assertForbidden(t, err, "admin only")
}

func TestMasterCard_CreateMasterCard_Anonymous(t *testing.T) {
	t.Parallel()
	uc := newMasterCardWriteUC(t, &mockMasterCardWriteRepo{}, true)
	_, err := uc.CreateMasterCard(anonCtx(), CreateMasterCardInput{MasterCardgroupID: masterTestDeckID, Front: "f", Back: "b"})
	assertUnauthenticated(t, err)
}

func TestMasterCard_CreateMasterCard_StampsUTCInstant(t *testing.T) {
	t.Parallel()

	mc := &mockMasterCardWriteRepo{}
	uc := newMasterCardWriteUC(t, mc, true).(*masterCardUsecase)
	now := time.Date(2024, 1, 2, 3, 4, 5, 0, time.FixedZone("UTC+9", 9*60*60))
	uc.clock = fixedClock{now: now}

	_, err := uc.CreateMasterCard(authedCtx("admin1"), CreateMasterCardInput{MasterCardgroupID: masterTestDeckID, Front: "hello", Back: "world"})
	require.NoError(t, err)
	require.Len(t, mc.createCalls, 1)
	createdAt := mc.createCalls[0].CreatedAt
	require.True(t, createdAt.Equal(now), "expected instant %v, got %v", now, createdAt)
	require.Same(t, time.UTC, createdAt.Location(), "expected UTC, got %v", createdAt.Location())
}

func TestMasterCard_CreateMasterCard_Success(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{}
	uc := newMasterCardWriteUC(t, mc, true)
	out, err := uc.CreateMasterCard(authedCtx("admin1"), CreateMasterCardInput{MasterCardgroupID: masterTestDeckID, Front: "  hello  ", Back: "world"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Duplicate != nil {
		t.Fatalf("expected no duplicate, got %+v", out.Duplicate)
	}
	if out.Card == nil {
		t.Fatal("expected created card")
	}
	if out.Card.Front != domain.CardText("hello") {
		t.Fatalf("front must be trimmed to %q, got %q", "hello", out.Card.Front)
	}
	if out.Card.MasterCardgroupID != masterTestDeckID {
		t.Fatalf("masterCardgroupID: want %q, got %q", masterTestDeckID, out.Card.MasterCardgroupID)
	}
	if len(mc.createCalls) != 1 {
		t.Fatalf("expected 1 Create call, got %d", len(mc.createCalls))
	}
}

func TestMasterCard_CreateMasterCard_DuplicateAsData(t *testing.T) {
	t.Parallel()
	existing := &domain.MasterCard{ID: "existing-id", MasterCardgroupID: masterTestDeckID, CardFace: domain.CardFace{Front: domain.CardText("Cat"), Back: domain.CardText("existing-back")}}
	mc := &mockMasterCardWriteRepo{
		createErr:         repository.ErrCardDuplicateFront,
		findByFrontResult: existing,
	}
	uc := newMasterCardWriteUC(t, mc, true)

	out, err := uc.CreateMasterCard(authedCtx("admin1"), CreateMasterCardInput{MasterCardgroupID: masterTestDeckID, Front: "  cat  ", Back: "new-back"})
	if err != nil {
		t.Fatalf("expected nil error (duplicate is data), got %v", err)
	}
	if out.Card != nil {
		t.Fatalf("expected nil Card on duplicate, got %+v", out.Card)
	}
	if out.Duplicate == nil {
		t.Fatal("expected Duplicate outcome on duplicate-front collision")
	}
	if out.Duplicate.ExistingID != "existing-id" {
		t.Errorf("ExistingID: want existing-id, got %q", out.Duplicate.ExistingID)
	}
	if out.Duplicate.ExistingBack != "existing-back" {
		t.Errorf("ExistingBack: want existing-back, got %q", out.Duplicate.ExistingBack)
	}
	// PostgreSQL citext matches "cat" and "Cat" case-insensitively.
	if mc.findByFrontValue != "cat" {
		t.Errorf("duplicate lookup front: want trimmed %q, got %q", "cat", mc.findByFrontValue)
	}
	if mc.findByFrontGroup != masterTestDeckID {
		t.Errorf("duplicate lookup group: want %q, got %q", masterTestDeckID, mc.findByFrontGroup)
	}
}

func TestMasterCard_CreateMasterCard_DuplicateLookupRace(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{
		createErr:      repository.ErrCardDuplicateFront,
		findByFrontErr: eris.New("db: connection reset"),
	}
	uc := newMasterCardWriteUC(t, mc, true)
	_, err := uc.CreateMasterCard(authedCtx("admin1"), CreateMasterCardInput{MasterCardgroupID: masterTestDeckID, Front: "hello", Back: "world"})
	assertInternalChain(t, err, "usecase: master card: lookup duplicate after 23505")
}

func TestMasterCard_CreateMasterCard_DuplicateLookup_PropagatesCancelled(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{
		createErr:      repository.ErrCardDuplicateFront,
		findByFrontErr: context.Canceled,
	}
	uc := newMasterCardWriteUC(t, mc, true)
	_, err := uc.CreateMasterCard(authedCtx("admin1"), CreateMasterCardInput{MasterCardgroupID: masterTestDeckID, Front: "hello", Back: "world"})
	assertCancelled(t, err)
	require.Equal(t, context.Canceled, err, "expected unwrapped context.Canceled, got %v", err)
}

func TestMasterCard_CreateMasterCard_EmptyGroupIDValidation(t *testing.T) {
	t.Parallel()
	uc := newMasterCardWriteUC(t, &mockMasterCardWriteRepo{}, true)
	_, err := uc.CreateMasterCard(authedCtx("admin1"), CreateMasterCardInput{MasterCardgroupID: "", Front: "f", Back: "b"})
	assertValidationError(t, err, "masterCardgroupId", "")
}

func TestMasterCard_CreateMasterCard_BackTooLongValidation(t *testing.T) {
	t.Parallel()
	uc := newMasterCardWriteUC(t, &mockMasterCardWriteRepo{}, true)
	long := strings.Repeat("x", domain.CardTextMax+1)
	_, err := uc.CreateMasterCard(authedCtx("admin1"), CreateMasterCardInput{MasterCardgroupID: masterTestDeckID, Front: "f", Back: long})
	assertValidationError(t, err, "back", "")
}

func TestMasterCard_CreateMasterCard_RepoErrorWrapped(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{createErr: eris.New("db boom")}
	uc := newMasterCardWriteUC(t, mc, true)
	_, err := uc.CreateMasterCard(authedCtx("admin1"), CreateMasterCardInput{MasterCardgroupID: masterTestDeckID, Front: "f", Back: "b"})
	assertInternalChain(t, err, "usecase: master card: create")
}

func TestMasterCard_CreateMasterCard_CreateRepo_PropagatesCancelled(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{createErr: context.Canceled}
	uc := newMasterCardWriteUC(t, mc, true)
	_, err := uc.CreateMasterCard(authedCtx("admin1"), CreateMasterCardInput{MasterCardgroupID: masterTestDeckID, Front: "f", Back: "b"})
	assertCancelled(t, err)
	require.Equal(t, context.Canceled, err, "expected unwrapped context.Canceled, got %v", err)
}

func TestMasterCard_UpdateMasterCard_NonAdminForbidden(t *testing.T) {
	t.Parallel()
	uc := newMasterCardWriteUC(t, &mockMasterCardWriteRepo{}, false)
	front := "f"
	_, err := uc.UpdateMasterCard(authedCtx("u1"), masterTestCardID, UpdateMasterCardInput{Front: &front})
	assertForbidden(t, err, "admin only")
}

func TestMasterCard_UpdateMasterCard_Success(t *testing.T) {
	t.Parallel()
	updated := &domain.MasterCard{ID: masterTestCardID, MasterCardgroupID: masterTestDeckID, CardFace: domain.CardFace{Front: domain.CardText("new-front"), Back: domain.CardText("new-back")}}
	mc := &mockMasterCardWriteRepo{updateResult: updated}
	uc := newMasterCardWriteUC(t, mc, true)

	front := "  new-front  "
	back := "new-back"
	out, err := uc.UpdateMasterCard(authedCtx("admin1"), masterTestCardID, UpdateMasterCardInput{Front: &front, Back: &back})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Validation != nil {
		t.Fatalf("expected no validation, got %+v", out.Validation)
	}
	if out.Card == nil || out.Card.ID != masterTestCardID {
		t.Fatalf("expected updated card %q, got %+v", masterTestCardID, out.Card)
	}
	if mc.updatePatch.Front == nil || *mc.updatePatch.Front != "new-front" {
		t.Fatalf("patch front must be trimmed to %q, got %v", "new-front", mc.updatePatch.Front)
	}
	if mc.updatePatch.Back == nil || *mc.updatePatch.Back != "new-back" {
		t.Fatalf("patch back: want %q, got %v", "new-back", mc.updatePatch.Back)
	}
}

func TestMasterCard_UpdateMasterCard_EmptyFrontValidationVariant(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{}
	uc := newMasterCardWriteUC(t, mc, true)
	empty := "   "
	out, err := uc.UpdateMasterCard(authedCtx("admin1"), masterTestCardID, UpdateMasterCardInput{Front: &empty})
	if err != nil {
		t.Fatalf("expected nil error (validation is data), got %v", err)
	}
	if out.Card != nil {
		t.Fatalf("expected nil Card on validation failure, got %+v", out.Card)
	}
	if out.Validation == nil || out.Validation.Field != "front" {
		t.Fatalf("expected Validation on field 'front', got %+v", out.Validation)
	}
	if mc.updateID != "" {
		t.Fatalf("repo.Update must not be called on validation failure, got id %q", mc.updateID)
	}
}

func TestMasterCard_UpdateMasterCard_NotFound(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{updateErr: repository.ErrNotFound}
	uc := newMasterCardWriteUC(t, mc, true)
	front := "f"
	_, err := uc.UpdateMasterCard(authedCtx("admin1"), masterTestCardID, UpdateMasterCardInput{Front: &front})
	assertValidationError(t, err, "id", "")
}

func TestMasterCard_UpdateMasterCard_DuplicateFrontValidation(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{updateErr: repository.ErrCardDuplicateFront}
	uc := newMasterCardWriteUC(t, mc, true)
	front := "existing-front"
	_, err := uc.UpdateMasterCard(authedCtx("admin1"), masterTestCardID, UpdateMasterCardInput{Front: &front})
	assertValidationError(t, err, "front", "A card with this front already exists in this cardgroup")
}

func TestMasterCard_UpdateMasterCard_RepoErrorWrapped(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{updateErr: eris.New("db boom")}
	uc := newMasterCardWriteUC(t, mc, true)
	front := "f"
	_, err := uc.UpdateMasterCard(authedCtx("admin1"), masterTestCardID, UpdateMasterCardInput{Front: &front})
	assertInternalChain(t, err, "usecase: master card: update")
}

func TestMasterCard_UpdateMasterCard_Anonymous(t *testing.T) {
	t.Parallel()
	uc := newMasterCardWriteUC(t, &mockMasterCardWriteRepo{}, true)
	front := "f"
	_, err := uc.UpdateMasterCard(anonCtx(), masterTestCardID, UpdateMasterCardInput{Front: &front})
	assertUnauthenticated(t, err)
}

func TestMasterCard_UpdateMasterCard_Update_PropagatesCancelled(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{updateErr: context.Canceled}
	uc := newMasterCardWriteUC(t, mc, true)
	front := "f"
	_, err := uc.UpdateMasterCard(authedCtx("admin1"), masterTestCardID, UpdateMasterCardInput{Front: &front})
	assertCancelled(t, err)
	require.Equal(t, context.Canceled, err, "expected unwrapped context.Canceled, got %v", err)
}

func TestMasterCard_DeleteMasterCard_NonAdminForbidden(t *testing.T) {
	t.Parallel()
	uc := newMasterCardWriteUC(t, &mockMasterCardWriteRepo{}, false)
	err := uc.DeleteMasterCard(authedCtx("u1"), masterTestCardID)
	assertForbidden(t, err, "admin only")
}

func TestMasterCard_DeleteMasterCard_Success(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{}
	uc := newMasterCardWriteUC(t, mc, true)
	if err := uc.DeleteMasterCard(authedCtx("admin1"), masterTestCardID); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !mc.deleteCalled || mc.deleteID != masterTestCardID {
		t.Fatalf("expected Delete called with %q, got called=%v id=%q", masterTestCardID, mc.deleteCalled, mc.deleteID)
	}
}

func TestMasterCard_DeleteMasterCard_NotFound(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{deleteErr: repository.ErrNotFound}
	uc := newMasterCardWriteUC(t, mc, true)
	err := uc.DeleteMasterCard(authedCtx("admin1"), masterTestCardID)
	assertValidationError(t, err, "id", "")
}

func TestMasterCard_DeleteMasterCard_RepoErrorWrapped(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{deleteErr: eris.New("db boom")}
	uc := newMasterCardWriteUC(t, mc, true)
	err := uc.DeleteMasterCard(authedCtx("admin1"), masterTestCardID)
	assertInternalChain(t, err, "usecase: master card: delete")
}

func TestMasterCard_DeleteMasterCard_Anonymous(t *testing.T) {
	t.Parallel()
	uc := newMasterCardWriteUC(t, &mockMasterCardWriteRepo{}, true)
	err := uc.DeleteMasterCard(anonCtx(), masterTestCardID)
	assertUnauthenticated(t, err)
}

func TestMasterCard_DeleteMasterCard_PropagatesCancelled(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{deleteErr: context.Canceled}
	uc := newMasterCardWriteUC(t, mc, true)
	err := uc.DeleteMasterCard(authedCtx("admin1"), masterTestCardID)
	assertCancelled(t, err)
	require.Equal(t, context.Canceled, err, "expected unwrapped context.Canceled, got %v", err)
}

func TestMasterCard_DeleteMasterCards_NonAdminForbidden(t *testing.T) {
	t.Parallel()
	uc := newMasterCardWriteUC(t, &mockMasterCardWriteRepo{}, false)
	_, err := uc.DeleteMasterCards(authedCtx("u1"), []string{"a", "b"})
	assertForbidden(t, err, "admin only")
}

func TestMasterCard_DeleteMasterCards_Success(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{deleteManyResult: 2}
	uc := newMasterCardWriteUC(t, mc, true)
	n, err := uc.DeleteMasterCards(authedCtx("admin1"), []string{uuid.NewString(), uuid.NewString(), uuid.NewString()})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n != 2 {
		t.Fatalf("expected deleted count 2, got %d", n)
	}
	if !mc.deleteManyCalled {
		t.Fatal("expected DeleteMany to be called")
	}
}

// A malformed UUID would abort the entire batch with SQLSTATE 22P02.
func TestMasterCard_DeleteMasterCards_DropsMalformedIDs(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{deleteManyResult: 2}
	uc := newMasterCardWriteUC(t, mc, true)

	const valid1 = cardCursorID
	valid2 := uuid.NewString()
	n, err := uc.DeleteMasterCards(authedCtx("admin1"), []string{strings.ToUpper(valid1), "not-a-uuid", valid2})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n != 2 {
		t.Fatalf("expected deleted count 2, got %d", n)
	}
	if len(mc.deleteManyIDs) != 2 || mc.deleteManyIDs[0] != valid1 || mc.deleteManyIDs[1] != domain.MasterCardID(valid2) {
		t.Fatalf("expected repo to receive only the valid ids in order, got %v", mc.deleteManyIDs)
	}
}

func TestMasterCard_DeleteMasterCards_DropsNonCanonicalUUIDForms(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{deleteManyResult: 2}
	uc := newMasterCardWriteUC(t, mc, true)
	ids := mixedBulkDeleteIDs()

	n, err := uc.DeleteMasterCards(authedCtx("admin1"), ids)
	require.NoError(t, err)
	require.Equal(t, int64(2), n)
	require.True(t, mc.deleteManyCalled)
	require.Equal(t, []domain.MasterCardID{cursorIDA, cursorIDB}, mc.deleteManyIDs)
}

func TestMasterCard_DeleteMasterCards_AllMalformedNoOp(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{}
	uc := newMasterCardWriteUC(t, mc, true)
	n, err := uc.DeleteMasterCards(authedCtx("admin1"), []string{"not-a-uuid", "also-junk"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n != 0 {
		t.Fatalf("expected 0, got %d", n)
	}
	if mc.deleteManyCalled {
		t.Fatal("DeleteMany must not be called for an all-malformed id list")
	}
}

func TestMasterCard_DeleteMasterCards_EmptyNoOp(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{}
	uc := newMasterCardWriteUC(t, mc, true)
	n, err := uc.DeleteMasterCards(authedCtx("admin1"), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n != 0 {
		t.Fatalf("expected 0, got %d", n)
	}
	if mc.deleteManyCalled {
		t.Fatal("DeleteMany must not be called for an empty id list")
	}
}

func TestMasterCard_DeleteMasterCards_OverCap(t *testing.T) {
	t.Parallel()
	uc := newMasterCardWriteUC(t, &mockMasterCardWriteRepo{}, true)
	ids := make([]string, maxBulkDelete+1)
	for i := range ids {
		ids[i] = "id"
	}
	_, err := uc.DeleteMasterCards(authedCtx("admin1"), ids)
	assertValidationError(t, err, "ids", "")
}

func TestMasterCard_DeleteMasterCards_RepoErrorWrapped(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{deleteManyErr: eris.New("db boom")}
	uc := newMasterCardWriteUC(t, mc, true)
	_, err := uc.DeleteMasterCards(authedCtx("admin1"), []string{uuid.NewString()})
	assertInternalChain(t, err, "usecase: master card: bulk delete")
}

func TestMasterCard_DeleteMasterCards_Anonymous(t *testing.T) {
	t.Parallel()
	uc := newMasterCardWriteUC(t, &mockMasterCardWriteRepo{}, true)
	_, err := uc.DeleteMasterCards(anonCtx(), []string{"a"})
	assertUnauthenticated(t, err)
}

func TestMasterCard_DeleteMasterCards_PropagatesCancelled(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{deleteManyErr: context.Canceled}
	uc := newMasterCardWriteUC(t, mc, true)
	_, err := uc.DeleteMasterCards(authedCtx("admin1"), []string{uuid.NewString()})
	assertCancelled(t, err)
	require.Equal(t, context.Canceled, err, "expected unwrapped context.Canceled, got %v", err)
}

func TestMasterCard_ImportMasterCards_NonAdminForbidden(t *testing.T) {
	t.Parallel()
	tx, _ := dictTxRunner()
	uc := newMasterCardImportUC(t, &mockMasterCardWriteRepo{}, tx, false, nil)
	_, err := uc.ImportMasterCards(authedCtx("u1"), ImportMasterCardsInput{MasterCardgroupID: masterTestDeckID, Payload: ImportText{Text: "x"}})
	assertForbidden(t, err, "admin only")
}

func TestMasterCard_ImportMasterCards_Anonymous(t *testing.T) {
	t.Parallel()
	tx, _ := dictTxRunner()
	uc := newMasterCardImportUC(t, &mockMasterCardWriteRepo{}, tx, true, nil)
	_, err := uc.ImportMasterCards(anonCtx(), ImportMasterCardsInput{MasterCardgroupID: masterTestDeckID, Payload: ImportText{Text: "x"}})
	assertUnauthenticated(t, err)
}

func TestMasterCard_ImportMasterCards_EmptyGroupID(t *testing.T) {
	t.Parallel()
	tx, _ := dictTxRunner()
	uc := newMasterCardImportUC(t, &mockMasterCardWriteRepo{}, tx, true, nil)
	_, err := uc.ImportMasterCards(authedCtx("admin1"), ImportMasterCardsInput{MasterCardgroupID: "", Payload: ImportText{Text: "x"}})
	assertValidationError(t, err, "masterCardgroupId", "")
}

func TestMasterCard_ImportMasterCards_EmptyPayload(t *testing.T) {
	t.Parallel()
	tx, _ := dictTxRunner()
	uc := newMasterCardImportUC(t, &mockMasterCardWriteRepo{}, tx, true, nil)
	_, err := uc.ImportMasterCards(authedCtx("admin1"), ImportMasterCardsInput{MasterCardgroupID: masterTestDeckID, Payload: ImportText{}})
	assertValidationError(t, err, "payload", "")
}

func TestMasterCard_ImportMasterCards_BadBase64(t *testing.T) {
	t.Parallel()
	tx, _ := dictTxRunner()
	uc := newMasterCardImportUC(t, &mockMasterCardWriteRepo{}, tx, true, nil)
	_, err := uc.ImportMasterCards(authedCtx("admin1"), ImportMasterCardsInput{MasterCardgroupID: masterTestDeckID, Payload: ImportText{Malformed: true}})
	assertValidationError(t, err, "payload", "")
}

func TestMasterCardUsecase_ImportStampsClockInstant(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{upsertResult: repository.UpsertManyTxResult{Inserted: 2}}
	tx, _ := dictTxRunner()
	uc := newMasterCardImportUC(t, mc, tx, true, nil).(*masterCardUsecase)
	now := time.Date(2024, 1, 2, 3, 4, 5, 0, time.FixedZone("UTC+9", 9*60*60))
	uc.clock = fixedClock{now: now}

	out, err := uc.ImportMasterCards(authedCtx("admin1"), ImportMasterCardsInput{
		MasterCardgroupID: masterTestDeckID,
		Payload:           buildPayload(t, [][2]string{{"apple", uniqueBack(1)}, {"banana", uniqueBack(2)}}),
	})
	require.NoError(t, err)
	require.Equal(t, int64(2), out.Inserted)
	require.Len(t, mc.upsertCaptured, 2)
	for _, card := range mc.upsertCaptured {
		require.Equal(t, now.UTC(), card.CreatedAt)
	}
}

func TestMasterCard_ImportMasterCards_InsertsAndUpdates(t *testing.T) {
	t.Parallel()
	process := func(string) ([]textdic.ParsedWord, []textdic.ValidationError) {
		return []textdic.ParsedWord{
			{Front: "Apple", Back: "back-a", Line: 1},
			{Front: "Banana", Back: "back-b", Line: 2},
		}, nil
	}
	mc := &mockMasterCardWriteRepo{upsertResult: repository.UpsertManyTxResult{Inserted: 1, Updated: 1}}
	tx, calls := dictTxRunner()
	uc := newMasterCardImportUC(t, mc, tx, true, process)

	out, err := uc.ImportMasterCards(authedCtx("admin1"), ImportMasterCardsInput{MasterCardgroupID: masterTestDeckID, Payload: ImportText{Text: "ignored"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Inserted != 1 || out.Updated != 1 {
		t.Fatalf("expected Inserted=1 Updated=1, got %d/%d", out.Inserted, out.Updated)
	}
	if len(out.Errors) != 0 {
		t.Fatalf("expected no per-line errors, got %d", len(out.Errors))
	}
	if *calls != 1 {
		t.Fatalf("expected the tx runner to run once, got %d", *calls)
	}
	if mc.upsertCalls != 1 || len(mc.upsertCaptured) != 2 {
		t.Fatalf("expected UpsertManyKeepPositionTx called once with 2 cards, got calls=%d cards=%d", mc.upsertCalls, len(mc.upsertCaptured))
	}
	for _, c := range mc.upsertCaptured {
		if c.MasterCardgroupID != masterTestDeckID {
			t.Fatalf("imported card must target deck %q, got %q", masterTestDeckID, c.MasterCardgroupID)
		}
	}
}

func TestMasterCard_ImportMasterCards_KeepsPositionOfExistingCards(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{upsertResult: repository.UpsertManyTxResult{Updated: 2}}
	tx, _ := dictTxRunner()
	uc := newMasterCardImportUC(t, mc, tx, true, nil)

	out, err := uc.ImportMasterCards(authedCtx("admin1"), ImportMasterCardsInput{
		MasterCardgroupID: masterTestDeckID,
		Payload:           buildPayload(t, [][2]string{{"apple", uniqueBack(1)}, {"banana", uniqueBack(2)}}),
	})
	require.NoError(t, err)
	require.Empty(t, out.Errors)
	require.Zero(t, out.Inserted)
	require.Equal(t, int64(2), out.Updated)
	require.Equal(t, 1, mc.upsertCalls, "expected UpsertManyKeepPositionTx to be called once")
	require.Len(t, mc.upsertCaptured, 2)
}

func TestMasterCard_ImportMasterCards_PerLineErrors(t *testing.T) {
	t.Parallel()
	process := func(string) ([]textdic.ParsedWord, []textdic.ValidationError) {
		return []textdic.ParsedWord{{Front: "Apple", Back: "back-a", Line: 1}},
			[]textdic.ValidationError{{Line: 2, Message: "lone front", Kind: textdic.SkipKindFrontOnly, Snippet: "Lone"}}
	}
	mc := &mockMasterCardWriteRepo{upsertResult: repository.UpsertManyTxResult{Inserted: 1}}
	tx, _ := dictTxRunner()
	uc := newMasterCardImportUC(t, mc, tx, true, process)

	out, err := uc.ImportMasterCards(authedCtx("admin1"), ImportMasterCardsInput{MasterCardgroupID: masterTestDeckID, Payload: ImportText{Text: "ignored"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Inserted != 1 {
		t.Fatalf("expected Inserted=1, got %d", out.Inserted)
	}
	if len(out.Errors) != 1 {
		t.Fatalf("expected 1 per-line error, got %d", len(out.Errors))
	}
	if out.Errors[0].Kind != CardImportErrKindFrontOnly || out.Errors[0].Line != 2 {
		t.Fatalf("unexpected mapped error: %+v", out.Errors[0])
	}
}

// Case variants collide under citext, and PostgreSQL rejects updating the same row twice in one upsert (SQLSTATE 21000).
func TestMasterCard_ImportMasterCards_DeduplicatesCaseInsensitiveFront(t *testing.T) {
	t.Parallel()
	process := func(string) ([]textdic.ParsedWord, []textdic.ValidationError) {
		return []textdic.ParsedWord{
			{Front: "Apple", Back: "first", Line: 1},
			{Front: "apple", Back: "second", Line: 2},
		}, nil
	}
	mc := &mockMasterCardWriteRepo{upsertResult: repository.UpsertManyTxResult{Inserted: 1}}
	tx, _ := dictTxRunner()
	uc := newMasterCardImportUC(t, mc, tx, true, process)

	out, err := uc.ImportMasterCards(authedCtx("admin1"), ImportMasterCardsInput{MasterCardgroupID: masterTestDeckID, Payload: ImportText{Text: "ignored"}})
	require.NoError(t, err)
	require.Len(t, mc.upsertCaptured, 1, "case-differing fronts must dedup to one row (citext)")
	require.Equal(t, domain.CardText("second"), mc.upsertCaptured[0].Back, "last occurrence wins")
	require.Len(t, out.Errors, 1)
	require.Equal(t, CardImportErrKindDuplicate, out.Errors[0].Kind)
	require.Equal(t, "first", out.Errors[0].Back)
	require.Contains(t, out.Errors[0].Message, "second", "diagnostic must reference the winning back")
}

func TestMasterCard_ImportMasterCards_OverCap(t *testing.T) {
	t.Parallel()
	process := func(string) ([]textdic.ParsedWord, []textdic.ValidationError) {
		words := make([]textdic.ParsedWord, cardImportParsedRowCap+1)
		for i := range words {
			words[i] = textdic.ParsedWord{Front: "f", Back: "b", Line: i + 1}
		}
		return words, nil
	}
	tx, calls := dictTxRunner()
	mc := &mockMasterCardWriteRepo{}
	uc := newMasterCardImportUC(t, mc, tx, true, process)
	_, err := uc.ImportMasterCards(authedCtx("admin1"), ImportMasterCardsInput{MasterCardgroupID: masterTestDeckID, Payload: ImportText{Text: "ignored"}})
	assertValidationError(t, err, "payload", fmt.Sprintf("payload exceeds %d row cap", cardImportParsedRowCap))
	if *calls != 0 || mc.upsertCalls != 0 {
		t.Fatalf("over-cap payload must not persist, got tx=%d upserts=%d", *calls, mc.upsertCalls)
	}
}

func TestMasterCard_ImportMasterCards_OverLengthFront(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a", domain.CardTextMax+1)
	process := func(string) ([]textdic.ParsedWord, []textdic.ValidationError) {
		return []textdic.ParsedWord{
			{Front: "Apple", Back: "back-a", Line: 1},
			{Front: long, Back: "back-b", Line: 2},
		}, nil
	}
	tx, calls := dictTxRunner()
	mc := &mockMasterCardWriteRepo{}
	uc := newMasterCardImportUC(t, mc, tx, true, process)
	out, err := uc.ImportMasterCards(authedCtx("admin1"), ImportMasterCardsInput{MasterCardgroupID: masterTestDeckID, Payload: ImportText{Text: "ignored"}})
	require.NoError(t, err)
	require.Equal(t, 1, *calls)
	require.Len(t, mc.upsertCaptured, 1)
	require.Equal(t, domain.CardText("Apple"), mc.upsertCaptured[0].Front)
	require.Len(t, out.Errors, 1)
	require.Equal(t, CardImportErrKindInvalidRow, out.Errors[0].Kind)
	require.Equal(t, 2, out.Errors[0].Line)
	require.Equal(t, fmt.Sprintf("front must be at most %d characters", domain.CardTextMax), out.Errors[0].Message)
}

func TestMasterCard_ImportMasterCards_OverLengthBack(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("b", domain.CardTextMax+1)
	process := func(string) ([]textdic.ParsedWord, []textdic.ValidationError) {
		return []textdic.ParsedWord{
			{Front: "Apple", Back: "back-a", Line: 1},
			{Front: "Banana", Back: long, Line: 2},
		}, nil
	}
	tx, calls := dictTxRunner()
	mc := &mockMasterCardWriteRepo{}
	uc := newMasterCardImportUC(t, mc, tx, true, process)
	out, err := uc.ImportMasterCards(authedCtx("admin1"), ImportMasterCardsInput{MasterCardgroupID: masterTestDeckID, Payload: ImportText{Text: "ignored"}})
	require.NoError(t, err)
	require.Equal(t, 1, *calls)
	require.Len(t, mc.upsertCaptured, 1)
	require.Equal(t, domain.CardText("Apple"), mc.upsertCaptured[0].Front)
	require.Len(t, out.Errors, 1)
	require.Equal(t, CardImportErrKindInvalidRow, out.Errors[0].Kind)
	require.Equal(t, 2, out.Errors[0].Line)
	require.Equal(t, fmt.Sprintf("back must be at most %d characters", domain.CardTextMax), out.Errors[0].Message)
}

func TestMasterCard_ImportMasterCards_EmptyParseNoPersist(t *testing.T) {
	t.Parallel()
	process := func(string) ([]textdic.ParsedWord, []textdic.ValidationError) {
		return nil, []textdic.ValidationError{{Line: 1, Message: "empty payload", Kind: textdic.SkipKindHard}}
	}
	mc := &mockMasterCardWriteRepo{}
	tx, calls := dictTxRunner()
	uc := newMasterCardImportUC(t, mc, tx, true, process)

	_, err := uc.ImportMasterCards(authedCtx("admin1"), ImportMasterCardsInput{MasterCardgroupID: masterTestDeckID, Payload: ImportText{Text: "ignored"}})
	assertValidationError(t, err, "payload", "empty payload")
	if *calls != 0 || mc.upsertCalls != 0 {
		t.Fatalf("empty parse must not open a tx or upsert, got calls=%d upserts=%d", *calls, mc.upsertCalls)
	}
}

func TestMasterCard_ImportMasterCards_PropagatesCancelled(t *testing.T) {
	t.Parallel()
	process := func(string) ([]textdic.ParsedWord, []textdic.ValidationError) {
		return []textdic.ParsedWord{{Front: "Apple", Back: "back-a", Line: 1}}, nil
	}
	mc := &mockMasterCardWriteRepo{upsertErr: context.Canceled}
	tx, _ := dictTxRunner()
	uc := newMasterCardImportUC(t, mc, tx, true, process)
	_, err := uc.ImportMasterCards(authedCtx("admin1"), ImportMasterCardsInput{MasterCardgroupID: masterTestDeckID, Payload: ImportText{Text: "ignored"}})
	assertCancelled(t, err)
	if err != context.Canceled {
		t.Fatalf("expected unwrapped context.Canceled, got %v", err)
	}
}

func TestMasterCard_ImportMasterCards_RepoErrorWrapped(t *testing.T) {
	t.Parallel()
	process := func(string) ([]textdic.ParsedWord, []textdic.ValidationError) {
		return []textdic.ParsedWord{{Front: "Apple", Back: "back-a", Line: 1}}, nil
	}
	mc := &mockMasterCardWriteRepo{upsertErr: eris.New("db boom")}
	tx, _ := dictTxRunner()
	uc := newMasterCardImportUC(t, mc, tx, true, process)
	_, err := uc.ImportMasterCards(authedCtx("admin1"), ImportMasterCardsInput{MasterCardgroupID: masterTestDeckID, Payload: ImportText{Text: "ignored"}})
	assertInternalChain(t, err, "usecase: master card: import")
}

func TestMasterCard_CreateMasterCard_NonexistentGroupValidation(t *testing.T) {
	t.Parallel()
	mc := &mockMasterCardWriteRepo{createErr: repository.ErrMasterCardgroupNotFound}
	uc := newMasterCardWriteUC(t, mc, true)
	_, err := uc.CreateMasterCard(authedCtx("admin1"), CreateMasterCardInput{MasterCardgroupID: masterTestDeckID, Front: "f", Back: "b"})
	assertValidationError(t, err, "masterCardgroupId", "")
}

func TestMasterCard_ImportMasterCards_NonexistentGroupValidation(t *testing.T) {
	t.Parallel()
	process := func(string) ([]textdic.ParsedWord, []textdic.ValidationError) {
		return []textdic.ParsedWord{{Front: "Apple", Back: "back-a", Line: 1}}, nil
	}
	mc := &mockMasterCardWriteRepo{upsertErr: repository.ErrMasterCardgroupNotFound}
	tx, _ := dictTxRunner()
	uc := newMasterCardImportUC(t, mc, tx, true, process)
	_, err := uc.ImportMasterCards(authedCtx("admin1"), ImportMasterCardsInput{MasterCardgroupID: masterTestDeckID, Payload: ImportText{Text: "ignored"}})
	assertValidationError(t, err, "masterCardgroupId", "")
}

func TestMasterCard_AdminWrites_CallerDemotedBeforeLock_Forbidden(t *testing.T) {
	testMasterCardAdminWrites(t, false)
}

func TestMasterCard_AdminWrites_UseTheGateTransaction(t *testing.T) {
	testMasterCardAdminWrites(t, true)
}

func testMasterCardAdminWrites(t *testing.T, admin bool) {
	t.Helper()
	for _, tc := range []struct{ op, want string }{
		{"create", "CreateTx"}, {"update", "UpdateTx"}, {"delete", "DeleteTx"},
		{"bulk delete", "DeleteManyTx"}, {"import", "UpsertManyKeepPositionTx"},
	} {
		t.Run(tc.op, func(t *testing.T) {
			caller := &callerTxStub{t: t, tx: &fakeTx{}, admin: admin}
			checker := &adminAuthChecker{admins: map[string]bool{"caller": true}}
			repo := &mockMasterCardWriteRepo{}
			uc := NewMasterCardUsecase(caller.run, repo, &mockMasterCardgroupReadRepo{}, NewAdminGate(checker, caller), newTestLogger())
			ctx := authedCtx("caller")
			var err error
			switch tc.op {
			case "create":
				_, err = uc.CreateMasterCard(ctx, CreateMasterCardInput{MasterCardgroupID: masterTestDeckID, Front: "front", Back: "back"})
			case "update":
				_, err = uc.UpdateMasterCard(ctx, masterTestCardID, UpdateMasterCardInput{})
			case "delete":
				err = uc.DeleteMasterCard(ctx, masterTestCardID)
			case "bulk delete":
				_, err = uc.DeleteMasterCards(ctx, []string{uuid.NewString()})
			case "import":
				_, err = uc.ImportMasterCards(ctx, ImportMasterCardsInput{MasterCardgroupID: masterTestDeckID, Payload: buildPayload(t, [][2]string{{"apple", uniqueBack(1)}})})
			}
			require.Equal(t, 1, checker.calls)
			require.Equal(t, []string{"lock", "read"}, caller.calls)
			if !admin {
				forbidden, ok := errors.AsType[*ucerr.ForbiddenError](err)
				require.True(t, ok)
				require.Same(t, forbidden, err)
				require.Empty(t, repo.operations)
				return
			}
			require.NoError(t, err)
			require.Equal(t, []string{tc.want}, repo.operations)
			require.Len(t, repo.txs, 1)
			require.Same(t, caller.tx, repo.txs[0])
		})
	}
}

func TestMasterCard_Create_DuplicateFront_LooksUpAfterTheTransactionEnds(t *testing.T) {
	t.Parallel()
	ended := false
	run := func(ctx context.Context, fn func(repository.Tx) error) error {
		err := fakeTxRunner()(ctx, fn)
		ended = true
		return err
	}
	repo := &mockMasterCardWriteRepo{
		createErr:         repository.ErrCardDuplicateFront,
		findByFrontResult: &domain.MasterCard{ID: "existing", Back: "back"},
		onLookup:          func() { require.True(t, ended) },
	}
	uc := NewMasterCardUsecase(run, repo, &mockMasterCardgroupReadRepo{}, newTestAdminGate(true), newTestLogger())
	out, err := uc.CreateMasterCard(authedCtx("caller"), CreateMasterCardInput{MasterCardgroupID: masterTestDeckID, Front: "front", Back: "back"})
	require.NoError(t, err)
	require.NotNil(t, out.Duplicate)
	require.Equal(t, "front", repo.findByFrontValue)
}

func TestMasterCard_DeleteMasterCards_NoParseableIDs_OpensNoTransaction(t *testing.T) {
	t.Parallel()
	run, calls := dictTxRunner()
	uc := NewMasterCardUsecase(run, &mockMasterCardWriteRepo{}, &mockMasterCardgroupReadRepo{}, newTestAdminGate(true), newTestLogger())
	deleted, err := uc.DeleteMasterCards(authedCtx("caller"), []string{"invalid", ""})
	require.NoError(t, err)
	require.Zero(t, deleted)
	require.Zero(t, *calls)
}

func TestCreateMasterCard_MalformedDeckID_DeckNotFound(t *testing.T) {
	t.Parallel()
	for _, id := range malformedMasterIDs() {
		run, calls := dictTxRunner()
		finder := &fakePublishedMasterFinder{}
		uc := NewMasterCardUsecase(run, panicMasterCardRepo{}, finder, newTestAdminGate(true), newTestLogger())
		out, err := uc.CreateMasterCard(authedCtx("admin1"), CreateMasterCardInput{MasterCardgroupID: id})
		assertValidationError(t, err, "masterCardgroupId", "master cardgroup not found")
		require.Zero(t, out)
		require.False(t, finder.called)
		require.Zero(t, *calls)
	}
}

func TestImportMasterCards_MalformedDeckID_DeckNotFound(t *testing.T) {
	t.Parallel()
	for _, id := range malformedMasterIDs() {
		run, calls := dictTxRunner()
		finder := &fakePublishedMasterFinder{}
		uc := NewMasterCardUsecase(run, panicMasterCardRepo{}, finder, newTestAdminGate(true), newTestLogger())
		out, err := uc.ImportMasterCards(authedCtx("admin1"), ImportMasterCardsInput{MasterCardgroupID: id})
		assertValidationError(t, err, "masterCardgroupId", "master cardgroup not found")
		require.Zero(t, out)
		require.False(t, finder.called)
		require.Zero(t, *calls)
	}
}

func TestUpdateMasterCard_MalformedID_NotFound(t *testing.T) {
	t.Parallel()
	for _, id := range malformedMasterIDs() {
		run, calls := dictTxRunner()
		finder := &fakePublishedMasterFinder{}
		uc := NewMasterCardUsecase(run, panicMasterCardRepo{}, finder, newTestAdminGate(true), newTestLogger())
		out, err := uc.UpdateMasterCard(authedCtx("admin1"), id, UpdateMasterCardInput{Front: ptr("valid")})
		assertValidationError(t, err, "id", "master card not found")
		require.Zero(t, out)
		require.False(t, finder.called)
		require.Zero(t, *calls)
	}
}

func TestUpdateMasterCard_InvalidFront_ReportedBeforeMalformedID(t *testing.T) {
	t.Parallel()
	for _, id := range malformedMasterIDs() {
		run, calls := dictTxRunner()
		finder := &fakePublishedMasterFinder{}
		uc := NewMasterCardUsecase(run, panicMasterCardRepo{}, finder, newTestAdminGate(true), newTestLogger())
		out, err := uc.UpdateMasterCard(authedCtx("admin1"), id, UpdateMasterCardInput{Front: ptr(" ")})
		require.NoError(t, err)
		require.NotNil(t, out.Validation)
		require.Equal(t, "front", out.Validation.Field)
		require.False(t, finder.called)
		require.Zero(t, *calls)
	}
}

func TestDeleteMasterCard_MalformedID_NotFound(t *testing.T) {
	t.Parallel()
	for _, id := range malformedMasterIDs() {
		run, calls := dictTxRunner()
		finder := &fakePublishedMasterFinder{}
		uc := NewMasterCardUsecase(run, panicMasterCardRepo{}, finder, newTestAdminGate(true), newTestLogger())
		err := uc.DeleteMasterCard(authedCtx("admin1"), id)
		assertValidationError(t, err, "id", "master card not found")
		require.False(t, finder.called)
		require.Zero(t, *calls)
	}
}
