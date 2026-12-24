package repository_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"backend/internal/auth"
	"backend/internal/database"
	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase"
)

func newMasterCatalogImportUsecaseForParityTest(t *testing.T) usecase.MasterCatalogImportUsecase {
	t.Helper()
	logger := slog.New(slog.DiscardHandler)
	mcgRepo := repository.NewMasterCardgroupRepository(testDB.GORM)
	mcRepo := repository.NewMasterCardRepository(testDB.GORM)
	cardRepo := repository.NewCardRepository(testDB.GORM)
	cgRepo := repository.NewCardgroupRepository(testDB.GORM)
	deckUC := usecase.NewMasterDeckUsecase(mcgRepo, mcRepo, cardRepo, cgRepo, repository.NewUserRoleRepository(testDB.GORM), repository.NewTxRunner(testDB.GORM), logger)
	return usecase.NewMasterCatalogImportUsecase(mcgRepo, deckUC)
}

func seedOwnedCardgroupWithCards(
	t *testing.T, ctx context.Context,
	ownerID, name string,
	fronts []struct{ front, back string },
) domain.CardgroupID {
	t.Helper()
	cardRepo := repository.NewCardRepository(testDB.GORM)
	now := time.Date(2026, 4, 26, 0, 0, 0, 0, time.UTC)

	cg, err := domain.NewCardgroup(domain.UserID(ownerID), domain.CardgroupName(name), now)
	require.NoError(t, err)
	seedCardgroup(t, ctx, cg)

	for i, f := range fronts {
		card, err := domain.NewCard(cg.ID, f.front, f.back, i, now)
		require.NoError(t, err)
		require.NoError(t, cardRepo.Create(ctx, card))
	}
	return cg.ID
}

func authenticatedContext(ctx context.Context, ownerID string) context.Context {
	return auth.ContextWithUser(ctx, &auth.AuthUser{
		Sub: ownerID,
	})
}

func requirePreviewMergeParity(t *testing.T, previewAdded, previewUpdated, mergeAdded, mergeUpdated int64) {
	t.Helper()
	require.Equal(t, mergeAdded, previewAdded, "preview.Added must equal merge.Added")
	require.Equal(t, mergeUpdated, previewUpdated, "preview.Updated must equal merge.Updated")
}

func TestMergeCaseFold_PreservesCardIDAndFSRS(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	ownerID := insertAuthUser(t, ctx)
	authedCtx := authenticatedContext(ctx, ownerID)
	masterID := seedMasterDeck(t, authedCtx, "Fold Master "+uuid.NewString(), []*domain.MasterCard{
		{ID: domain.MasterCardID(uuid.NewString()), CardFace: domain.CardFace{Front: domain.CardText("Apple"), Back: domain.CardText("catalog-back")}, Position: 0},
	})
	destID := seedOwnedCardgroupWithCards(t, ctx, ownerID, "My Deck "+uuid.NewString(), []struct{ front, back string }{
		{front: "apple", back: "learner-back"},
	})

	cardRepo := repository.NewCardRepository(testDB.GORM)
	fsrsRepo := repository.NewUserCardFSRSRepository(testDB.GORM)
	original, err := cardRepo.FindByCardgroupAndFront(ctx, destID, "apple")
	require.NoError(t, err)
	studiedAt := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	state := domain.NewUserCardFSRSForNewCard(domain.UserID(ownerID), original.ID, studiedAt)
	state.State = domain.FSRSState{
		Due:           studiedAt.Add(21 * 24 * time.Hour),
		Stability:     19.5,
		Difficulty:    4.2,
		ScheduledDays: 21,
		Reps:          8,
		Lapses:        1,
		Phase:         domain.FSRSPhaseReview,
		LastReview:    studiedAt,
	}
	require.NoError(t, testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return upsertUserCardFSRSTx(ctx, tx, state)
	}))
	before, err := fsrsRepo.FindByUserAndCardIDs(ctx, ownerID, []string{string(original.ID)})
	require.NoError(t, err)
	require.Contains(t, before, string(original.ID))

	uc := newMasterCatalogImportUsecaseForParityTest(t)
	preview, err := uc.PreviewMergeMaster(authedCtx, usecase.MergeMasterInput{MasterCardgroupID: masterID, CardgroupID: string(destID)})
	require.NoError(t, err)
	require.Equal(t, int64(0), preview.Added)
	require.Equal(t, int64(1), preview.Updated)
	merge, err := uc.MergeMaster(authedCtx, usecase.MergeMasterInput{MasterCardgroupID: masterID, CardgroupID: string(destID)})
	require.NoError(t, err)
	requirePreviewMergeParity(t, preview.Added, preview.Updated, merge.Added, merge.Updated)

	stored := listCardsByCardgroup(t, ctx, string(destID))
	require.Len(t, stored, 1)
	require.Equal(t, string(original.ID), stored[0].ID)
	require.Equal(t, domain.CardText("Apple"), stored[0].Front)
	require.Equal(t, domain.CardText("catalog-back"), stored[0].Back)
	after, err := fsrsRepo.FindByUserAndCardIDs(ctx, ownerID, []string{string(original.ID)})
	require.NoError(t, err)
	require.Equal(t, before[string(original.ID)], after[string(original.ID)])
}

func TestMergeCaseFold_ExactVariantWins(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	authedCtx := authenticatedContext(ctx, ownerID)
	masterID := seedMasterDeck(t, authedCtx, "Exact Master "+uuid.NewString(), []*domain.MasterCard{
		{ID: domain.MasterCardID(uuid.NewString()), CardFace: domain.CardFace{Front: domain.CardText("Apple"), Back: domain.CardText("catalog-back")}, Position: 0},
	})
	destID := seedOwnedCardgroupWithCards(t, ctx, ownerID, "Exact Deck "+uuid.NewString(), []struct{ front, back string }{
		{front: "apple", back: "lower-back"},
		{front: "Apple", back: "exact-back"},
	})
	cardRepo := repository.NewCardRepository(testDB.GORM)
	lower, err := cardRepo.FindByCardgroupAndFront(ctx, destID, "apple")
	require.NoError(t, err)
	exact, err := cardRepo.FindByCardgroupAndFront(ctx, destID, "Apple")
	require.NoError(t, err)

	uc := newMasterCatalogImportUsecaseForParityTest(t)
	preview, err := uc.PreviewMergeMaster(authedCtx, usecase.MergeMasterInput{MasterCardgroupID: masterID, CardgroupID: string(destID)})
	require.NoError(t, err)
	merge, err := uc.MergeMaster(authedCtx, usecase.MergeMasterInput{MasterCardgroupID: masterID, CardgroupID: string(destID)})
	require.NoError(t, err)
	requirePreviewMergeParity(t, preview.Added, preview.Updated, merge.Added, merge.Updated)
	require.Equal(t, int64(0), merge.Added)
	require.Equal(t, int64(1), merge.Updated)

	stored := listCardsByCardgroup(t, ctx, string(destID))
	require.Len(t, stored, 2)
	gotLower, err := cardRepo.FindByID(ctx, lower.ID)
	require.NoError(t, err)
	require.Equal(t, domain.CardText("apple"), gotLower.Front)
	require.Equal(t, domain.CardText("lower-back"), gotLower.Back)
	gotExact, err := cardRepo.FindByID(ctx, exact.ID)
	require.NoError(t, err)
	require.Equal(t, domain.CardText("Apple"), gotExact.Front)
	require.Equal(t, domain.CardText("catalog-back"), gotExact.Back)
}

func TestMergeCaseFold_OldestVariantWins(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	authedCtx := authenticatedContext(ctx, ownerID)
	masterID := seedMasterDeck(t, authedCtx, "Oldest Master "+uuid.NewString(), []*domain.MasterCard{
		{ID: domain.MasterCardID(uuid.NewString()), CardFace: domain.CardFace{Front: domain.CardText("Apple"), Back: domain.CardText("catalog-back")}, Position: 0},
	})
	destID := seedOwnedCardgroupWithCards(t, ctx, ownerID, "Oldest Deck "+uuid.NewString(), nil)
	cardRepo := repository.NewCardRepository(testDB.GORM)
	older := newCard(destID, "APPLE", "older-back")
	older.CreatedAt = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	newer := newCard(destID, "apple", "newer-back")
	newer.CreatedAt = older.CreatedAt.Add(time.Hour)
	require.NoError(t, cardRepo.Create(ctx, older))
	require.NoError(t, cardRepo.Create(ctx, newer))

	uc := newMasterCatalogImportUsecaseForParityTest(t)
	preview, err := uc.PreviewMergeMaster(authedCtx, usecase.MergeMasterInput{MasterCardgroupID: masterID, CardgroupID: string(destID)})
	require.NoError(t, err)
	merge, err := uc.MergeMaster(authedCtx, usecase.MergeMasterInput{MasterCardgroupID: masterID, CardgroupID: string(destID)})
	require.NoError(t, err)
	requirePreviewMergeParity(t, preview.Added, preview.Updated, merge.Added, merge.Updated)
	require.Equal(t, int64(0), merge.Added)
	require.Equal(t, int64(1), merge.Updated)

	gotOlder, err := cardRepo.FindByID(ctx, older.ID)
	require.NoError(t, err)
	require.Equal(t, domain.CardText("Apple"), gotOlder.Front)
	require.Equal(t, domain.CardText("catalog-back"), gotOlder.Back)
	gotNewer, err := cardRepo.FindByID(ctx, newer.ID)
	require.NoError(t, err)
	require.Equal(t, domain.CardText("apple"), gotNewer.Front)
	require.Equal(t, domain.CardText("newer-back"), gotNewer.Back)
}

// With one connection, a pooled read would always block on the connection held by the merge transaction.
func TestMergeMaster_Integration_OneConnectionPool_Completes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	authedCtx := authenticatedContext(ctx, ownerID)
	masterID := seedMasterDeck(t, authedCtx, "Pool Master "+uuid.NewString(), []*domain.MasterCard{
		masterCardFixture("front", "back", 0),
	})
	destID := seedOwnedCardgroupWithCards(t, ctx, ownerID, "Pool Deck "+uuid.NewString(), nil)

	db, err := database.Open(ctx, database.Config{URL: testDSN, MaxConns: 1})
	require.NoError(t, err)
	t.Cleanup(db.Close)
	logger := slog.New(slog.DiscardHandler)
	mcgRepo := repository.NewMasterCardgroupRepository(db.GORM)
	deckUC := usecase.NewMasterDeckUsecase(mcgRepo, repository.NewMasterCardRepository(db.GORM),
		repository.NewCardRepository(db.GORM), repository.NewCardgroupRepository(db.GORM), repository.NewUserRoleRepository(db.GORM), repository.NewTxRunner(db.GORM), logger)
	uc := usecase.NewMasterCatalogImportUsecase(mcgRepo, deckUC)

	mergeCtx, cancel := context.WithTimeout(authedCtx, 10*time.Second)
	defer cancel()
	merge, err := uc.MergeMaster(mergeCtx, usecase.MergeMasterInput{MasterCardgroupID: masterID, CardgroupID: string(destID)})
	require.NoError(t, err)
	require.Equal(t, int64(1), merge.Added)
}
