package usecase

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"backend/internal/domain"
)

func TestCardUsecase_BulkDelete_EmptyIDs(t *testing.T) {
	t.Parallel()
	cardRepo := &mockCardRepository{}
	cgRepo := &mockCardgroupRepoForCard{}
	uc := &cardUsecase{cardRepo: cardRepo, cardgroupRepo: cgRepo, logger: newTestLogger()}

	n, err := uc.BulkDelete(authedCtx("u1"), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n != 0 {
		t.Fatalf("expected 0 deleted, got %d", n)
	}
	if cardRepo.deleteByIDsCalls != 0 {
		t.Fatalf("expected 0 DeleteByIDs invocations, got %d", cardRepo.deleteByIDsCalls)
	}
}

func TestCardUsecase_BulkDelete_Anonymous(t *testing.T) {
	t.Parallel()
	cardRepo := &mockCardRepository{}
	cgRepo := &mockCardgroupRepoForCard{}
	uc := &cardUsecase{cardRepo: cardRepo, cardgroupRepo: cgRepo, logger: newTestLogger()}

	_, err := uc.BulkDelete(anonCtx(), []string{"c1", "c2"})
	assertUnauthenticated(t, err)
	if cardRepo.deleteByIDsCalls != 0 {
		t.Fatalf("expected 0 DeleteByIDs invocations on anonymous, got %d", cardRepo.deleteByIDsCalls)
	}
}

func TestCardUsecase_BulkDelete_AnonymousWithEmptyIDs(t *testing.T) {
	t.Parallel()
	uc := &cardUsecase{cardRepo: &mockCardRepository{}, cardgroupRepo: &mockCardgroupRepoForCard{}, logger: newTestLogger()}
	_, err := uc.BulkDelete(anonCtx(), nil)
	assertUnauthenticated(t, err)
}

func TestCardUsecase_BulkDelete_AllOwn(t *testing.T) {
	t.Parallel()
	cardRepo := &mockCardRepository{
		deleteByIDsResult: 3,
	}
	cgRepo := &mockCardgroupRepoForCard{}
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	uc := &cardUsecase{cardRepo: cardRepo, cardgroupRepo: cgRepo, logger: logger}

	n, err := uc.BulkDelete(authedCtx("u1"), []string{uuid.NewString(), uuid.NewString(), uuid.NewString()})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n != 3 {
		t.Fatalf("expected 3 deleted, got %d", n)
	}
	if cardRepo.deleteByIDsCalls != 1 {
		t.Fatalf("expected 1 DeleteByIDs invocation, got %d", cardRepo.deleteByIDsCalls)
	}
	if cardRepo.capturedDeleteOwn != "u1" {
		t.Fatalf("expected DeleteByIDs to receive owner=u1, got %q", cardRepo.capturedDeleteOwn)
	}
	if len(cardRepo.capturedDeleteIDs) != 3 {
		t.Fatalf("expected 3 ids passed to DeleteByIDs, got %d", len(cardRepo.capturedDeleteIDs))
	}
	require.NotContains(t, buf.String(), "bulk delete: partial match")
}

func TestCardUsecase_BulkDelete_DropsMalformedIDs(t *testing.T) {
	t.Parallel()
	cardRepo := &mockCardRepository{deleteByIDsResult: 2}
	cgRepo := &mockCardgroupRepoForCard{}
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	uc := &cardUsecase{cardRepo: cardRepo, cardgroupRepo: cgRepo, logger: logger}

	const valid1 = cardCursorID
	valid2 := uuid.NewString()
	n, err := uc.BulkDelete(authedCtx("u1"), []string{strings.ToUpper(valid1), "not-a-uuid", valid2})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n != 2 {
		t.Fatalf("expected 2 deleted, got %d", n)
	}
	if cardRepo.deleteByIDsCalls != 1 {
		t.Fatalf("expected 1 DeleteByIDs invocation, got %d", cardRepo.deleteByIDsCalls)
	}
	if len(cardRepo.capturedDeleteIDs) != 2 ||
		cardRepo.capturedDeleteIDs[0] != valid1 || cardRepo.capturedDeleteIDs[1] != domain.CardID(valid2) {
		t.Fatalf("expected repo to receive only the valid ids in order, got %v", cardRepo.capturedDeleteIDs)
	}
	// Counting the original IDs keeps malformed skips visible in the partial-match log.
	logged := buf.String()
	if !strings.Contains(logged, "bulk delete: partial match") || !strings.Contains(logged, `"requested":3`) {
		t.Fatalf("expected partial-match log against the original count of 3, got %q", logged)
	}
}

func mixedBulkDeleteIDs() []string {
	const id = cardCursorID
	return []string{cursorIDA, "urn:uuid:" + id, "{" + id + "}", strings.ReplaceAll(id, "-", ""), cursorIDB}
}

func TestCardUsecase_BulkDelete_DropsNonCanonicalUUIDForms(t *testing.T) {
	t.Parallel()
	repo := &mockCardRepository{deleteByIDsResult: 2}
	uc := NewCardUsecase(repo, &mockCardgroupRepoForCard{}, newTestLogger())
	ids := mixedBulkDeleteIDs()

	n, err := uc.BulkDelete(authedCtx("u1"), ids)
	require.NoError(t, err)
	require.Equal(t, int64(2), n)
	require.Equal(t, 1, repo.deleteByIDsCalls)
	require.Equal(t, []domain.CardID{cursorIDA, cursorIDB}, repo.capturedDeleteIDs)
}

func TestCardUsecase_BulkDelete_AllMalformedIDs(t *testing.T) {
	t.Parallel()
	cardRepo := &mockCardRepository{}
	cgRepo := &mockCardgroupRepoForCard{}
	uc := &cardUsecase{cardRepo: cardRepo, cardgroupRepo: cgRepo, logger: newTestLogger()}

	n, err := uc.BulkDelete(authedCtx("u1"), []string{"not-a-uuid", "also-junk"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n != 0 {
		t.Fatalf("expected 0 deleted, got %d", n)
	}
	if cardRepo.deleteByIDsCalls != 0 {
		t.Fatalf("expected 0 DeleteByIDs invocations, got %d", cardRepo.deleteByIDsCalls)
	}
}

func TestCardUsecase_BulkDelete_RepoError_IsInternal(t *testing.T) {
	t.Parallel()
	cardRepo := &mockCardRepository{deleteByIDsErr: errors.New("db: connection reset")}
	uc := &cardUsecase{cardRepo: cardRepo, cardgroupRepo: &mockCardgroupRepoForCard{}, logger: newTestLogger()}

	n, err := uc.BulkDelete(authedCtx("u1"), []string{uuid.NewString()})
	if n != 0 {
		t.Fatalf("expected 0 deleted on repo error, got %d", n)
	}
	assertInternalChain(t, err, "usecase: card: bulk delete")
	if cardRepo.deleteByIDsCalls != 1 {
		t.Fatalf("expected 1 DeleteByIDs invocation, got %d", cardRepo.deleteByIDsCalls)
	}
}

func TestCardUsecase_BulkDelete_RepoCancelled_PassesThroughUnwrapped(t *testing.T) {
	t.Parallel()
	cardRepo := &mockCardRepository{deleteByIDsErr: context.Canceled}
	uc := &cardUsecase{cardRepo: cardRepo, cardgroupRepo: &mockCardgroupRepoForCard{}, logger: newTestLogger()}

	n, err := uc.BulkDelete(authedCtx("u1"), []string{uuid.NewString()})
	if n != 0 {
		t.Fatalf("expected 0 deleted on cancellation, got %d", n)
	}
	assertCancelled(t, err)
	if err != context.Canceled {
		t.Fatalf("expected unwrapped context.Canceled, got %T: %v", err, err)
	}
	if cardRepo.deleteByIDsCalls != 1 {
		t.Fatalf("expected 1 DeleteByIDs invocation, got %d", cardRepo.deleteByIDsCalls)
	}
}

func TestCardUsecase_BulkDelete_ExactlyAtCap(t *testing.T) {
	t.Parallel()
	ids := make([]string, maxBulkDelete)
	for i := range ids {
		ids[i] = uuid.NewString()
	}
	cardRepo := &mockCardRepository{deleteByIDsResult: maxBulkDelete}
	uc := &cardUsecase{cardRepo: cardRepo, cardgroupRepo: &mockCardgroupRepoForCard{}, logger: newTestLogger()}

	_, err := uc.BulkDelete(authedCtx("u1"), ids)
	require.NoError(t, err)
	require.Len(t, cardRepo.capturedDeleteIDs, maxBulkDelete)
}

func TestCardUsecase_BulkDelete_RejectsTooManyIDs(t *testing.T) {
	t.Parallel()
	ids := make([]string, maxBulkDelete+1)
	for i := range ids {
		ids[i] = fmt.Sprintf("c%d", i)
	}
	cardRepo := &mockCardRepository{}
	cgRepo := &mockCardgroupRepoForCard{}
	uc := &cardUsecase{cardRepo: cardRepo, cardgroupRepo: cgRepo, logger: newTestLogger()}

	_, err := uc.BulkDelete(authedCtx("u1"), ids)
	assertValidationError(t, err, "ids", fmt.Sprintf("at most %d ids per call", maxBulkDelete))
	if cardRepo.deleteByIDsCalls != 0 {
		t.Fatalf("expected 0 DeleteByIDs invocations, got %d", cardRepo.deleteByIDsCalls)
	}
}
