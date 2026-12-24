package repository_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"backend/internal/domain"
	"backend/internal/repository"
)

func newMCGForCardTest(name string) *domain.MasterCardgroup {
	now := time.Now().UTC().Truncate(time.Microsecond)
	return &domain.MasterCardgroup{
		ID:               uuid.NewString(),
		Name:             domain.CardgroupName(name + " " + uuid.NewString()),
		Version:          1,
		Status:           domain.MasterStatusDraft,
		IsDefaultStarter: false,
		SortOrder:        0,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
}

func insertMCGForCardTest(t *testing.T, ctx context.Context, name string) *domain.MasterCardgroup {
	t.Helper()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)
	mcg := newMCGForCardTest(name)
	createMasterCardgroupForTest(t, ctx, repo, mcg)
	return mcg
}

func createMasterCardForTest(t *testing.T, ctx context.Context, repo repository.MasterCardRepository, card *domain.MasterCard) {
	t.Helper()
	require.NoError(t, repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error { return repo.CreateTx(ctx, tx, card) }))
}

func newMasterCard(masterCardgroupID, front, back string, position int) *domain.MasterCard {
	now := time.Now().UTC().Truncate(time.Microsecond)
	return &domain.MasterCard{
		ID:                uuid.NewString(),
		MasterCardgroupID: masterCardgroupID,
		CardFace: domain.CardFace{
			Front: domain.CardText(front),
			Back:  domain.CardText(back),
		},
		Position:  position,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func TestMasterCardRepository_CreateAndListByMasterCardgroup(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcgRepo := repository.NewMasterCardgroupRepository(testDB.GORM)
	mcg := newMCGForCardTest("CreateList-Group-A")
	createMasterCardgroupForTest(t, ctx, mcgRepo, mcg)

	repo := repository.NewMasterCardRepository(testDB.GORM)

	c2 := newMasterCard(mcg.ID, "CreateList-front-2", "back-2", 2)
	c2.UpdatedAt = time.Unix(1, 0).UTC()
	c0 := newMasterCard(mcg.ID, "CreateList-front-0", "back-0", 0)
	c1 := newMasterCard(mcg.ID, "CreateList-front-1", "back-1", 1)
	createMasterCardForTest(t, ctx, repo, c2)
	createMasterCardForTest(t, ctx, repo, c0)
	createMasterCardForTest(t, ctx, repo, c1)

	got, err := repo.ListByMasterCardgroup(ctx, mcg.ID)
	require.NoError(t, err)
	require.Len(t, got, 3)

	require.Equal(t, 0, got[0].Position)
	require.Equal(t, 1, got[1].Position)
	require.Equal(t, 2, got[2].Position)

	require.Equal(t, domain.CardText("CreateList-front-0"), got[0].Front)
	require.Equal(t, domain.CardText("back-0"), got[0].Back)
	require.Equal(t, mcg.ID, got[0].MasterCardgroupID)

	require.Equal(t, domain.CardText("CreateList-front-1"), got[1].Front)
	require.Equal(t, domain.CardText("back-2"), got[2].Back)
	require.Equal(t, c2.UpdatedAt, got[2].UpdatedAt,
		"Create must copy the database-assigned updated_at back into the aggregate")
	require.NotEqual(t, time.Unix(1, 0).UTC(), c2.UpdatedAt)
}

func TestMasterCardRepository_ListByMasterCardgroup_EmptyID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardRepository(testDB.GORM)

	got, err := repo.ListByMasterCardgroup(ctx, "")
	require.NoError(t, err)
	require.Nil(t, got)
}

func TestMasterCardRepository_UpsertManyTx_AllInserts(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "Upsert-AllInserts-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	cards := []*domain.MasterCard{
		newMasterCard(mcg.ID, "UpsertIns-f1", "b1", 0),
		newMasterCard(mcg.ID, "UpsertIns-f2", "b2", 1),
		newMasterCard(mcg.ID, "UpsertIns-f3", "b3", 2),
	}

	var result repository.UpsertManyTxResult
	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var txErr error
		result, txErr = repo.UpsertManyTx(ctx, repository.NewTxForTest(tx), cards)
		return txErr
	})
	require.NoError(t, err)
	require.Equal(t, int64(3), result.Inserted)
	require.Equal(t, int64(0), result.Updated)

	stored, err := repo.ListByMasterCardgroup(ctx, mcg.ID)
	require.NoError(t, err)
	require.Len(t, stored, 3)
}

func TestMasterCardRepository_UpsertManyTx_AllUpdates(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "Upsert-AllUpdates-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	initial := []*domain.MasterCard{
		newMasterCard(mcg.ID, "UpsertUpd-f1", "old-b1", 0),
		newMasterCard(mcg.ID, "UpsertUpd-f2", "old-b2", 1),
	}
	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_, txErr := repo.UpsertManyTx(ctx, repository.NewTxForTest(tx), initial)
		return txErr
	})
	require.NoError(t, err)

	updated := []*domain.MasterCard{
		newMasterCard(mcg.ID, "UpsertUpd-f1", "new-b1", 0),
		newMasterCard(mcg.ID, "UpsertUpd-f2", "new-b2", 1),
	}
	var result repository.UpsertManyTxResult
	err = testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var txErr error
		result, txErr = repo.UpsertManyTx(ctx, repository.NewTxForTest(tx), updated)
		return txErr
	})
	require.NoError(t, err)
	require.Equal(t, int64(0), result.Inserted)
	require.Equal(t, int64(2), result.Updated)

	stored, err := repo.ListByMasterCardgroup(ctx, mcg.ID)
	require.NoError(t, err)
	require.Len(t, stored, 2)
	byFront := make(map[domain.CardText]*domain.MasterCard, len(stored))
	for _, c := range stored {
		byFront[c.Front] = c
	}
	require.Equal(t, domain.CardText("new-b1"), byFront[domain.CardText("UpsertUpd-f1")].Back)
	require.Equal(t, domain.CardText("new-b2"), byFront[domain.CardText("UpsertUpd-f2")].Back)
}

func TestMasterCardRepository_UpsertManyTx_CaseInsensitiveFront(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "Upsert-CaseInsensitive-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_, txErr := repo.UpsertManyTx(ctx, repository.NewTxForTest(tx), []*domain.MasterCard{
			newMasterCard(mcg.ID, "Drive", "old-back", 0),
		})
		return txErr
	})
	require.NoError(t, err)

	var result repository.UpsertManyTxResult
	err = testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var txErr error
		result, txErr = repo.UpsertManyTx(ctx, repository.NewTxForTest(tx), []*domain.MasterCard{
			newMasterCard(mcg.ID, "drive", "new-back", 0),
		})
		return txErr
	})
	require.NoError(t, err)
	require.Equal(t, int64(0), result.Inserted)
	require.Equal(t, int64(1), result.Updated)

	stored, err := repo.ListByMasterCardgroup(ctx, mcg.ID)
	require.NoError(t, err)
	require.Len(t, stored, 1)
	require.Equal(t, domain.CardText("new-back"), stored[0].Back)
	require.Equal(t, domain.CardText("Drive"), stored[0].Front)
}

func TestMasterCardRepository_UpsertManyTx_Mixed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "Upsert-Mixed-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	pre := []*domain.MasterCard{
		newMasterCard(mcg.ID, "UpsertMix-shared-1", "old-bs1", 0),
		newMasterCard(mcg.ID, "UpsertMix-shared-2", "old-bs2", 1),
	}
	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_, txErr := repo.UpsertManyTx(ctx, repository.NewTxForTest(tx), pre)
		return txErr
	})
	require.NoError(t, err)

	batch := []*domain.MasterCard{
		newMasterCard(mcg.ID, "UpsertMix-shared-1", "new-bs1", 0),
		newMasterCard(mcg.ID, "UpsertMix-shared-2", "new-bs2", 1),
		newMasterCard(mcg.ID, "UpsertMix-new-1", "bn1", 2),
		newMasterCard(mcg.ID, "UpsertMix-new-2", "bn2", 3),
		newMasterCard(mcg.ID, "UpsertMix-new-3", "bn3", 4),
	}
	var result repository.UpsertManyTxResult
	err = testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var txErr error
		result, txErr = repo.UpsertManyTx(ctx, repository.NewTxForTest(tx), batch)
		return txErr
	})
	require.NoError(t, err)
	require.Equal(t, int64(3), result.Inserted)
	require.Equal(t, int64(2), result.Updated)

	stored, err := repo.ListByMasterCardgroup(ctx, mcg.ID)
	require.NoError(t, err)
	require.Len(t, stored, 5)
}

func TestMasterCardRepository_UpsertManyKeepPositionTx_KeepsPositionOnConflict(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "Upsert-KeepPosition-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	initial := []*domain.MasterCard{
		newMasterCard(mcg.ID, "apple", "old-back-1", 5),
		newMasterCard(mcg.ID, "Banana", "old-back-2", 6),
	}
	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_, txErr := repo.UpsertManyTx(ctx, repository.NewTxForTest(tx), initial)
		return txErr
	})
	require.NoError(t, err)

	batch := []*domain.MasterCard{
		newMasterCard(mcg.ID, "apple", "new-back-1", 0),
		newMasterCard(mcg.ID, "banana", "new-back-2", 0),
		newMasterCard(mcg.ID, "cherry", "fresh-back", 7),
	}
	var result repository.UpsertManyTxResult
	err = testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var txErr error
		result, txErr = repo.UpsertManyKeepPositionTx(ctx, repository.NewTxForTest(tx), batch)
		return txErr
	})
	require.NoError(t, err)
	require.Equal(t, repository.UpsertManyTxResult{Inserted: 1, Updated: 2}, result)

	for i, original := range initial {
		got, err := repo.FindByID(ctx, original.ID)
		require.NoError(t, err)
		require.Equal(t, original.Front, got.Front)
		require.Equal(t, batch[i].Back, got.Back)
		require.Equal(t, original.Position, got.Position)
	}
	got, err := repo.FindByID(ctx, batch[2].ID)
	require.NoError(t, err)
	require.Equal(t, batch[2].Front, got.Front)
	require.Equal(t, batch[2].Back, got.Back)
	require.Equal(t, batch[2].Position, got.Position)
}

func TestMasterCardRepository_UpsertManyTx_EmptySlice(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "Upsert-Empty-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	var result repository.UpsertManyTxResult
	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var txErr error
		result, txErr = repo.UpsertManyTx(ctx, repository.NewTxForTest(tx), nil)
		return txErr
	})
	require.NoError(t, err)
	require.Equal(t, repository.UpsertManyTxResult{}, result)

	stored, err := repo.ListByMasterCardgroup(ctx, mcg.ID)
	require.NoError(t, err)
	require.Empty(t, stored)
}

func TestMasterCardRepository_ListFrontsByMasterCardgroupTx(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "ListFronts-Group")
	other := insertMCGForCardTest(t, ctx, "ListFronts-OtherGroup")
	repo := repository.NewMasterCardRepository(testDB.GORM)
	createMasterCardForTest(t, ctx, repo, newMasterCard(other.ID, "ListFronts-banana2", "back-other", 0))

	cards := []*domain.MasterCard{
		newMasterCard(mcg.ID, "ListFronts-cherry", "back-c", 2),
		newMasterCard(mcg.ID, "ListFronts-apple", "back-a", 0),
		newMasterCard(mcg.ID, "ListFronts-banana", "back-b", 1),
	}
	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_, txErr := repo.UpsertManyTx(ctx, repository.NewTxForTest(tx), cards)
		return txErr
	})
	require.NoError(t, err)

	var fronts []string
	err = testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var txErr error
		fronts, txErr = repo.ListFrontsByMasterCardgroupTx(ctx, repository.NewTxForTest(tx), mcg.ID)
		return txErr
	})
	require.NoError(t, err)
	require.Equal(t, []string{
		"ListFronts-apple",
		"ListFronts-banana",
		"ListFronts-cherry",
	}, fronts)
}

func TestMasterCardRepository_DeleteByMasterCardgroupAndFrontsTx(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardRepository(testDB.GORM)

	mcgA := insertMCGForCardTest(t, ctx, "DeleteByFronts-GroupA")
	mcgB := insertMCGForCardTest(t, ctx, "DeleteByFronts-GroupB")

	deleteA := newMasterCard(mcgA.ID, "DeleteByFronts-shared", "back-a", 0)
	keepA := newMasterCard(mcgA.ID, "DeleteByFronts-keep-a", "back-keep", 1)
	keepB := newMasterCard(mcgB.ID, "DeleteByFronts-shared", "back-b", 0)
	for _, c := range []*domain.MasterCard{deleteA, keepA, keepB} {
		createMasterCardForTest(t, ctx, repo, c)
	}

	var affected int64
	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var txErr error
		affected, txErr = repo.DeleteByMasterCardgroupAndFrontsTx(ctx, repository.NewTxForTest(tx), mcgA.ID, []string{"DeleteByFronts-shared"})
		return txErr
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), affected)

	storedA, err := repo.ListByMasterCardgroup(ctx, mcgA.ID)
	require.NoError(t, err)
	require.Len(t, storedA, 1)
	require.Equal(t, domain.CardText("DeleteByFronts-keep-a"), storedA[0].Front)

	storedB, err := repo.ListByMasterCardgroup(ctx, mcgB.ID)
	require.NoError(t, err)
	require.Len(t, storedB, 1)
	require.Equal(t, domain.CardText("DeleteByFronts-shared"), storedB[0].Front)

	var noopAffected int64
	err = testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var txErr error
		noopAffected, txErr = repo.DeleteByMasterCardgroupAndFrontsTx(ctx, repository.NewTxForTest(tx), mcgA.ID, nil)
		return txErr
	})
	require.NoError(t, err)
	require.Equal(t, int64(0), noopAffected)
}

func TestMasterCardRepository_DeleteByMasterCardgroupAndFrontsTx_SpansChunks(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardRepository(testDB.GORM)
	mcg := insertMCGForCardTest(t, ctx, "DeleteByFronts-SpansChunks")

	// This puts one match in the final chunk and exceeds pgx's limit of 65,535 parameters per statement.
	const count = 15001
	const pad = 55000
	cards := make([]*domain.MasterCard, count+1)
	fronts := make([]string, 0, pad+count)
	for i := range pad {
		fronts = append(fronts, fmt.Sprintf("Absent-%05d", i))
	}
	for i := range cards {
		front := fmt.Sprintf("Front-%05d", i)
		cards[i] = newMasterCard(mcg.ID, front, "back", i)
		if i < count {
			fronts = append(fronts, front)
		}
	}
	var affected int64
	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, txErr := repo.UpsertManyTx(ctx, repository.NewTxForTest(tx), cards); txErr != nil {
			return txErr
		}
		var txErr error
		affected, txErr = repo.DeleteByMasterCardgroupAndFrontsTx(ctx, repository.NewTxForTest(tx), mcg.ID, fronts)
		return txErr
	})
	require.NoError(t, err)
	require.Equal(t, int64(count), affected)

	stored, err := repo.ListByMasterCardgroup(ctx, mcg.ID)
	require.NoError(t, err)
	require.Len(t, stored, 1)
	require.Equal(t, domain.CardText(fmt.Sprintf("Front-%05d", count)), stored[0].Front)
}

func TestMasterCardRepository_Create_DuplicateFront(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "DupFront-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	first := newMasterCard(mcg.ID, "DupFront-same-front", "back-one", 0)
	createMasterCardForTest(t, ctx, repo, first)

	second := newMasterCard(mcg.ID, "DupFront-same-front", "back-two", 1)
	err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error { return repo.CreateTx(ctx, tx, second) })
	require.ErrorIs(t, err, repository.ErrCardDuplicateFront,
		"Create with duplicate (master_cardgroup_id, front) must return ErrCardDuplicateFront")

	stored, listErr := repo.ListByMasterCardgroup(ctx, mcg.ID)
	require.NoError(t, listErr)
	require.Len(t, stored, 1)
}

func TestMasterCardRepository_Create_DuplicateFront_CaseInsensitive(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "DupFront-CI-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	first := newMasterCard(mcg.ID, "DupCI-Cat", "back-cap", 0)
	createMasterCardForTest(t, ctx, repo, first)

	second := newMasterCard(mcg.ID, "dupci-cat", "back-lower", 1)
	err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error { return repo.CreateTx(ctx, tx, second) })
	require.ErrorIs(t, err, repository.ErrCardDuplicateFront,
		"case-only-differing front must collide on the citext unique index")

	stored, listErr := repo.ListByMasterCardgroup(ctx, mcg.ID)
	require.NoError(t, listErr)
	require.Len(t, stored, 1)
}

func TestMasterCardRepository_Update_DuplicateFront(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "UpdDupFront-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	first := newMasterCard(mcg.ID, "UpdDup-front-one", "back-one", 0)
	createMasterCardForTest(t, ctx, repo, first)
	second := newMasterCard(mcg.ID, "UpdDup-front-two", "back-two", 1)
	createMasterCardForTest(t, ctx, repo, second)

	front := "UpdDup-front-one"
	err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		_, txErr := repo.UpdateTx(ctx, tx, second.ID, repository.MasterCardUpdate{Front: &front})
		return txErr
	})
	require.ErrorIs(t, err, repository.ErrCardDuplicateFront,
		"Update onto an existing (master_cardgroup_id, front) must return ErrCardDuplicateFront")
}

func TestMasterCardRepository_Update_DuplicateFront_CaseInsensitive(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "UpdDupFront-CI-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	first := newMasterCard(mcg.ID, "UpdDupCI-Cat", "back-cap", 0)
	createMasterCardForTest(t, ctx, repo, first)
	second := newMasterCard(mcg.ID, "UpdDupCI-Dog", "back-dog", 1)
	createMasterCardForTest(t, ctx, repo, second)

	front := "upddupci-cat"
	err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		_, txErr := repo.UpdateTx(ctx, tx, second.ID, repository.MasterCardUpdate{Front: &front})
		return txErr
	})
	require.ErrorIs(t, err, repository.ErrCardDuplicateFront,
		"case-only-differing rename must collide on the citext unique index")
}

func TestMasterCardRepository_Update(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "Update-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	card := newMasterCard(mcg.ID, "Update-front", "Update-back", 0)
	createMasterCardForTest(t, ctx, repo, card)

	newFront := "Update-front-2"
	newBack := "Update-back-2"
	var updated *domain.MasterCard
	err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		var txErr error
		updated, txErr = repo.UpdateTx(ctx, tx, card.ID, repository.MasterCardUpdate{Front: &newFront, Back: &newBack})
		return txErr
	})
	require.NoError(t, err)
	require.NotNil(t, updated)
	require.Equal(t, domain.CardText(newFront), updated.Front)
	require.Equal(t, domain.CardText(newBack), updated.Back)

	newBackOnly := "Update-back-3"
	var updated2 *domain.MasterCard
	err = repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		var txErr error
		updated2, txErr = repo.UpdateTx(ctx, tx, card.ID, repository.MasterCardUpdate{Back: &newBackOnly})
		return txErr
	})
	require.NoError(t, err)
	require.Equal(t, domain.CardText(newFront), updated2.Front, "Front must be preserved when only Back is patched")
	require.Equal(t, domain.CardText(newBackOnly), updated2.Back)

	var noop *domain.MasterCard
	err = repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		var txErr error
		noop, txErr = repo.UpdateTx(ctx, tx, card.ID, repository.MasterCardUpdate{})
		return txErr
	})
	require.NoError(t, err)
	require.Equal(t, domain.CardText(newFront), noop.Front)
	require.Equal(t, domain.CardText(newBackOnly), noop.Back)

	err = repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		_, txErr := repo.UpdateTx(ctx, tx, uuid.NewString(), repository.MasterCardUpdate{Front: &newFront})
		return txErr
	})
	require.ErrorIs(t, err, repository.ErrNotFound)
}

func TestMasterCardRepository_DeleteMany(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "DeleteMany-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	c0 := newMasterCard(mcg.ID, "DeleteMany-front-0", "back", 0)
	c1 := newMasterCard(mcg.ID, "DeleteMany-front-1", "back", 1)
	c2 := newMasterCard(mcg.ID, "DeleteMany-front-2", "back", 2)
	createMasterCardForTest(t, ctx, repo, c0)
	createMasterCardForTest(t, ctx, repo, c1)
	createMasterCardForTest(t, ctx, repo, c2)

	var n int64
	err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		var txErr error
		n, txErr = repo.DeleteManyTx(ctx, tx, []string{c0.ID, c1.ID, uuid.NewString()})
		return txErr
	})
	require.NoError(t, err)
	require.Equal(t, int64(2), n, "only the two existing ids count toward the delete")

	stored, err := repo.ListByMasterCardgroup(ctx, mcg.ID)
	require.NoError(t, err)
	require.Len(t, stored, 1)
	require.Equal(t, c2.ID, stored[0].ID)

	err = repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		var txErr error
		n, txErr = repo.DeleteManyTx(ctx, tx, nil)
		return txErr
	})
	require.NoError(t, err)
	require.Equal(t, int64(0), n)
	stored, err = repo.ListByMasterCardgroup(ctx, mcg.ID)
	require.NoError(t, err)
	require.Len(t, stored, 1, "empty-slice DeleteMany must not delete every row")
}

func TestMasterCardRepository_FindByMasterCardgroupAndFront(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "FindByFront-Group")
	other := insertMCGForCardTest(t, ctx, "FindByFront-Other")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	card := newMasterCard(mcg.ID, "FindByFront-Cat", "cat-back", 0)
	createMasterCardForTest(t, ctx, repo, card)

	got, err := repo.FindByMasterCardgroupAndFront(ctx, mcg.ID, "findbyfront-cat")
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Equal(t, card.ID, got.ID)
	require.Equal(t, domain.CardText("cat-back"), got.Back)

	_, err = repo.FindByMasterCardgroupAndFront(ctx, mcg.ID, "FindByFront-NoSuchFront")
	require.ErrorIs(t, err, repository.ErrNotFound)

	_, err = repo.FindByMasterCardgroupAndFront(ctx, other.ID, "FindByFront-Cat")
	require.ErrorIs(t, err, repository.ErrNotFound)
}

func insertMasterCardsSeq(t *testing.T, ctx context.Context, repo repository.MasterCardRepository, mcgID, prefix string, n int) []*domain.MasterCard {
	t.Helper()
	now := time.Now().UTC()
	cards := make([]*domain.MasterCard, n)
	for i := 0; i < n; i++ {
		c := newMasterCard(mcgID, fmt.Sprintf("%s-front-%d", prefix, i), "back", i)
		c.CreatedAt = now.Add(time.Duration(i) * time.Hour)
		createMasterCardForTest(t, ctx, repo, c)
		cards[i] = c
	}
	for i, c := range cards {
		got, err := repo.ListByMasterCardgroup(ctx, mcgID)
		require.NoError(t, err)
		// Cursor comparisons need the microsecond precision PostgreSQL stores.
		for _, g := range got {
			if g.ID == c.ID {
				cards[i] = g
				break
			}
		}
	}
	return cards
}

func TestMasterCardRepository_FindPageByMasterCardgroup_ForwardByPosition(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "MCPage-ForwardPos-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	cards := insertMasterCardsSeq(t, ctx, repo, mcg.ID, "MCPage-ForwardPos", 5)

	got, err := repo.FindPageByMasterCardgroup(
		ctx, mcg.ID, nil, 2, nil,
	)
	require.NoError(t, err)
	total, err := repo.CountByMasterCardgroup(ctx, mcg.ID, nil)
	require.NoError(t, err)
	require.Equal(t, int64(5), total)
	require.Len(t, got, 2)
	require.Equal(t, cards[0].ID, got[0].ID)
	require.Equal(t, cards[1].ID, got[1].ID)

	pos1 := cards[1].Position
	got, err = repo.FindPageByMasterCardgroup(
		ctx, mcg.ID,
		&repository.MasterCardCursor{ID: cards[1].ID, Position: &pos1},
		2, nil,
	)
	require.NoError(t, err)
	total, err = repo.CountByMasterCardgroup(ctx, mcg.ID, nil)
	require.NoError(t, err)
	require.Equal(t, int64(5), total)
	require.Len(t, got, 2)
	require.Equal(t, cards[2].ID, got[0].ID)
	require.Equal(t, cards[3].ID, got[1].ID)

	pos3 := cards[3].Position
	got, err = repo.FindPageByMasterCardgroup(
		ctx, mcg.ID,
		&repository.MasterCardCursor{ID: cards[3].ID, Position: &pos3},
		2, nil,
	)
	require.NoError(t, err)
	total, err = repo.CountByMasterCardgroup(ctx, mcg.ID, nil)
	require.NoError(t, err)
	require.Equal(t, int64(5), total)
	require.Len(t, got, 1)
	require.Equal(t, cards[4].ID, got[0].ID)
}

func TestMasterCardRepository_FindPageByMasterCardgroup_HasNextViaPlusOne(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "MCPage-PlusOne-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	cards := insertMasterCardsSeq(t, ctx, repo, mcg.ID, "MCPage-PlusOne", 3)

	page1, err := repo.FindPageByMasterCardgroup(ctx, mcg.ID, nil, 3, nil)
	require.NoError(t, err)
	total, err := repo.CountByMasterCardgroup(ctx, mcg.ID, nil)
	require.NoError(t, err)
	require.Equal(t, int64(3), total)
	require.Len(t, page1, 3, "+1 fetch returns the trailing extra row")
	require.True(t, len(page1) > 2, "extra row signals hasNextPage=true")

	require.Equal(t, cards[0].ID, page1[0].ID)
	require.Equal(t, cards[1].ID, page1[1].ID)

	pos1 := cards[1].Position
	page2, err := repo.FindPageByMasterCardgroup(
		ctx, mcg.ID,
		&repository.MasterCardCursor{ID: cards[1].ID, Position: &pos1},
		3, nil,
	)
	require.NoError(t, err)
	require.Len(t, page2, 1, "last page returns fewer than want+1 rows")
	require.False(t, len(page2) > 2, "no extra row signals hasNextPage=false")
	require.Equal(t, cards[2].ID, page2[0].ID)
}

func TestMasterCardRepository_FindPageByMasterCardgroup_Search(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "MCPage-Search-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	frontMatch := newMasterCard(mcg.ID, "MCPage-Search-APPLE-front", "no-hit-back", 0)
	backMatch := newMasterCard(mcg.ID, "MCPage-Search-other-front", "ripe apple here", 1)
	miss1 := newMasterCard(mcg.ID, "MCPage-Search-banana", "yellow", 2)
	miss2 := newMasterCard(mcg.ID, "MCPage-Search-cherry", "red", 3)
	for _, c := range []*domain.MasterCard{frontMatch, backMatch, miss1, miss2} {
		createMasterCardForTest(t, ctx, repo, c)
	}

	search := "apple"
	got, err := repo.FindPageByMasterCardgroup(
		ctx, mcg.ID, nil, 10, &search,
	)
	require.NoError(t, err)
	total, err := repo.CountByMasterCardgroup(ctx, mcg.ID, &search)
	require.NoError(t, err)
	require.Equal(t, int64(2), total, "search totalCount counts only matching rows")
	require.Len(t, got, 2)
	gotIDs := map[string]bool{got[0].ID: true, got[1].ID: true}
	require.True(t, gotIDs[frontMatch.ID], "front 'APPLE' must match case-insensitively")
	require.True(t, gotIDs[backMatch.ID], "back 'apple' must match")
	require.False(t, gotIDs[miss1.ID])
	require.False(t, gotIDs[miss2.ID])

	pctRow := newMasterCard(mcg.ID, "MCPage-Search-50%off", "disc_ount", 4)
	createMasterCardForTest(t, ctx, repo, pctRow)

	pct := "%"
	gotPct, err := repo.FindPageByMasterCardgroup(
		ctx, mcg.ID, nil, 10, &pct,
	)
	require.NoError(t, err)
	totalPct, err := repo.CountByMasterCardgroup(ctx, mcg.ID, &pct)
	require.NoError(t, err)
	require.Equal(t, int64(1), totalPct, "literal '%%' must match exactly the one row containing it, not all rows")
	require.Len(t, gotPct, 1)
	require.Equal(t, pctRow.ID, gotPct[0].ID)

	und := "_"
	gotUnd, err := repo.FindPageByMasterCardgroup(
		ctx, mcg.ID, nil, 10, &und,
	)
	require.NoError(t, err)
	totalUnd, err := repo.CountByMasterCardgroup(ctx, mcg.ID, &und)
	require.NoError(t, err)
	require.Equal(t, int64(1), totalUnd, "literal '_' must not act as a single-char wildcard")
	require.Len(t, gotUnd, 1)
	require.Equal(t, pctRow.ID, gotUnd[0].ID)
}

func TestMasterCardRepository_FindPageByMasterCardgroup_EmptySearchTreatedAsNil(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "MCPage-EmptySearch-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	insertMasterCardsSeq(t, ctx, repo, mcg.ID, "MCPage-EmptySearch", 3)

	whitespace := "   "
	got, err := repo.FindPageByMasterCardgroup(
		ctx, mcg.ID, nil, 100, &whitespace,
	)
	require.NoError(t, err)
	total, err := repo.CountByMasterCardgroup(ctx, mcg.ID, &whitespace)
	require.NoError(t, err)
	require.Equal(t, int64(3), total,
		"all-whitespace search must NOT filter totalCount (treated as no search)")
	require.Len(t, got, 3,
		"all-whitespace search must NOT filter the page (treated as no search)")
}

func TestMasterCardRepository_FindPageByMasterCardgroup_TotalCountScopedToGroup(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardRepository(testDB.GORM)
	mcg1 := insertMCGForCardTest(t, ctx, "MCPage-Scope-Group1")
	mcg2 := insertMCGForCardTest(t, ctx, "MCPage-Scope-Group2")

	insertMasterCardsSeq(t, ctx, repo, mcg1.ID, "MCPage-Scope1", 3)
	insertMasterCardsSeq(t, ctx, repo, mcg2.ID, "MCPage-Scope2", 5)

	_, err := repo.FindPageByMasterCardgroup(
		ctx, mcg1.ID, nil, 100, nil,
	)
	require.NoError(t, err)
	total1, err := repo.CountByMasterCardgroup(ctx, mcg1.ID, nil)
	require.NoError(t, err)
	require.Equal(t, int64(3), total1)

	_, err = repo.FindPageByMasterCardgroup(
		ctx, mcg2.ID, nil, 100, nil,
	)
	require.NoError(t, err)
	total2, err := repo.CountByMasterCardgroup(ctx, mcg2.ID, nil)
	require.NoError(t, err)
	require.Equal(t, int64(5), total2)
}

func TestMasterCardRepository_FindPageByMasterCardgroup_ZeroPageReturnsTotal(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "MCPage-ZeroPage-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	insertMasterCardsSeq(t, ctx, repo, mcg.ID, "MCPage-ZeroPage", 4)

	cards, err := repo.FindPageByMasterCardgroup(
		ctx, mcg.ID, nil, 0, nil,
	)
	require.NoError(t, err)
	total, err := repo.CountByMasterCardgroup(ctx, mcg.ID, nil)
	require.NoError(t, err)
	require.NotNil(t, cards)
	require.Empty(t, cards)
	require.Equal(t, int64(4), total)
}

func TestMasterCardRepository_FindByID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "MCFindByID-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	card := newMasterCard(mcg.ID, "MCFindByID-front", "back", 5)
	createMasterCardForTest(t, ctx, repo, card)

	got, err := repo.FindByID(ctx, card.ID)
	require.NoError(t, err)
	require.Equal(t, card.ID, got.ID)
	require.Equal(t, mcg.ID, got.MasterCardgroupID)
	require.Equal(t, domain.CardText("MCFindByID-front"), got.Front)
	require.Equal(t, 5, got.Position)

	_, err = repo.FindByID(ctx, uuid.NewString())
	require.ErrorIs(t, err, repository.ErrNotFound)
}

func TestMasterCardRepository_Delete(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "Delete-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	card := newMasterCard(mcg.ID, "Delete-front", "back", 0)
	createMasterCardForTest(t, ctx, repo, card)

	stored, err := repo.ListByMasterCardgroup(ctx, mcg.ID)
	require.NoError(t, err)
	require.Len(t, stored, 1)

	require.NoError(t, repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error { return repo.DeleteTx(ctx, tx, card.ID) }))

	after, err := repo.ListByMasterCardgroup(ctx, mcg.ID)
	require.NoError(t, err)
	require.Empty(t, after)

	err = repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error { return repo.DeleteTx(ctx, tx, uuid.NewString()) })
	require.ErrorIs(t, err, repository.ErrNotFound)
}

func TestMasterCardRepository_Create_NonexistentMasterCardgroup(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardRepository(testDB.GORM)

	card := newMasterCard(uuid.NewString(), "Nonexistent-FK-front", "back", 0)
	err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error { return repo.CreateTx(ctx, tx, card) })
	require.Error(t, err)
	require.ErrorIs(t, err, repository.ErrMasterCardgroupNotFound)
	require.ErrorIs(t, err, repository.ErrNotFound)
}
