package repository_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"pgregory.net/rapid"

	"backend/internal/domain"
	"backend/internal/repository"
)

func newMCGForCardTest(name string) *domain.MasterCardgroup {
	now := time.Now().UTC().Truncate(time.Microsecond)
	return &domain.MasterCardgroup{
		ID:               domain.MasterCardgroupID(uuid.NewString()),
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
		ID:                domain.MasterCardID(uuid.NewString()),
		MasterCardgroupID: domain.MasterCardgroupID(masterCardgroupID),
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

	c2 := newMasterCard(string(mcg.ID), "CreateList-front-2", "back-2", 2)
	c2.UpdatedAt = time.Unix(1, 0).UTC()
	c0 := newMasterCard(string(mcg.ID), "CreateList-front-0", "back-0", 0)
	c1 := newMasterCard(string(mcg.ID), "CreateList-front-1", "back-1", 1)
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

func TestMasterCardRepository_UpsertManyTx_Property_MatchesFrontMap(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	repo := repository.NewMasterCardRepository(testDB.GORM)
	runTx := repository.NewTxRunner(testDB.GORM)
	words := []string{"apple", "Apple", "pear", "Pear", "plum", "Plum", "peach", "Peach"}
	fronts := rapid.SliceOfNDistinct(rapid.SampledFrom(words), 0, 4, strings.ToLower)

	rapid.Check(t, func(rt *rapid.T) {
		mcg := insertMCGForCardTest(t, ctx, "Upsert")
		var existing, batch, stored []frontRow
		for i, front := range fronts.Draw(rt, "existing") {
			card := newMasterCard(string(mcg.ID), front, fmt.Sprintf("old-%d", i), i)
			createMasterCardForTest(t, ctx, repo, card)
			existing = append(existing, frontRow{string(card.ID), card.CardFace})
		}
		var cards []*domain.MasterCard
		for i, front := range fronts.Draw(rt, "batch") {
			card := newMasterCard(string(mcg.ID), front, fmt.Sprintf("new-%d", i), i)
			cards = append(cards, card)
			batch = append(batch, frontRow{string(card.ID), card.CardFace})
		}
		var result repository.UpsertManyTxResult
		require.NoError(rt, runTx(ctx, func(tx repository.Tx) error {
			var err error
			result, err = repo.UpsertManyTx(ctx, tx, cards)
			return err
		}))
		rows, err := repo.ListByMasterCardgroup(ctx, mcg.ID)
		require.NoError(rt, err)
		for _, card := range rows {
			stored = append(stored, frontRow{string(card.ID), card.CardFace})
		}
		checkUpsertFrontMap(rt, strings.ToLower, existing, batch, stored, result)
	})
}

func TestMasterCardRepository_UpsertManyTx_CaseInsensitiveFront(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "Upsert-CaseInsensitive-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_, txErr := repo.UpsertManyTx(ctx, repository.NewTxForTest(tx), []*domain.MasterCard{
			newMasterCard(string(mcg.ID), "Drive", "old-back", 0),
		})
		return txErr
	})
	require.NoError(t, err)

	var result repository.UpsertManyTxResult
	err = testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var txErr error
		result, txErr = repo.UpsertManyTx(ctx, repository.NewTxForTest(tx), []*domain.MasterCard{
			newMasterCard(string(mcg.ID), "drive", "new-back", 0),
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

func TestMasterCardRepository_UpsertManyKeepPositionTx_KeepsPositionOnConflict(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "Upsert-KeepPosition-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	initial := []*domain.MasterCard{
		newMasterCard(string(mcg.ID), "apple", "old-back-1", 5),
		newMasterCard(string(mcg.ID), "Banana", "old-back-2", 6),
	}
	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_, txErr := repo.UpsertManyTx(ctx, repository.NewTxForTest(tx), initial)
		return txErr
	})
	require.NoError(t, err)

	batch := []*domain.MasterCard{
		newMasterCard(string(mcg.ID), "apple", "new-back-1", 0),
		newMasterCard(string(mcg.ID), "banana", "new-back-2", 0),
		newMasterCard(string(mcg.ID), "cherry", "fresh-back", 7),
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

func TestMasterCardRepository_ListFrontsByMasterCardgroupTx(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "ListFronts-Group")
	other := insertMCGForCardTest(t, ctx, "ListFronts-OtherGroup")
	repo := repository.NewMasterCardRepository(testDB.GORM)
	createMasterCardForTest(t, ctx, repo, newMasterCard(string(other.ID), "ListFronts-banana2", "back-other", 0))

	cards := []*domain.MasterCard{
		newMasterCard(string(mcg.ID), "ListFronts-cherry", "back-c", 2),
		newMasterCard(string(mcg.ID), "ListFronts-apple", "back-a", 0),
		newMasterCard(string(mcg.ID), "ListFronts-banana", "back-b", 1),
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

	deleteA := newMasterCard(string(mcgA.ID), "DeleteByFronts-shared", "back-a", 0)
	keepA := newMasterCard(string(mcgA.ID), "DeleteByFronts-keep-a", "back-keep", 1)
	keepB := newMasterCard(string(mcgB.ID), "DeleteByFronts-shared", "back-b", 0)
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
		cards[i] = newMasterCard(string(mcg.ID), front, "back", i)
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

	first := newMasterCard(string(mcg.ID), "DupFront-same-front", "back-one", 0)
	createMasterCardForTest(t, ctx, repo, first)

	second := newMasterCard(string(mcg.ID), "DupFront-same-front", "back-two", 1)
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

	first := newMasterCard(string(mcg.ID), "DupCI-Cat", "back-cap", 0)
	createMasterCardForTest(t, ctx, repo, first)

	second := newMasterCard(string(mcg.ID), "dupci-cat", "back-lower", 1)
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

	first := newMasterCard(string(mcg.ID), "UpdDup-front-one", "back-one", 0)
	createMasterCardForTest(t, ctx, repo, first)
	second := newMasterCard(string(mcg.ID), "UpdDup-front-two", "back-two", 1)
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

	first := newMasterCard(string(mcg.ID), "UpdDupCI-Cat", "back-cap", 0)
	createMasterCardForTest(t, ctx, repo, first)
	second := newMasterCard(string(mcg.ID), "UpdDupCI-Dog", "back-dog", 1)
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

	card := newMasterCard(string(mcg.ID), "Update-front", "Update-back", 0)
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
		_, txErr := repo.UpdateTx(ctx, tx, domain.MasterCardID(uuid.NewString()), repository.MasterCardUpdate{Front: &newFront})
		return txErr
	})
	require.ErrorIs(t, err, repository.ErrNotFound)
}

func TestMasterCardRepository_DeleteMany(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "DeleteMany-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	c0 := newMasterCard(string(mcg.ID), "DeleteMany-front-0", "back", 0)
	c1 := newMasterCard(string(mcg.ID), "DeleteMany-front-1", "back", 1)
	c2 := newMasterCard(string(mcg.ID), "DeleteMany-front-2", "back", 2)
	createMasterCardForTest(t, ctx, repo, c0)
	createMasterCardForTest(t, ctx, repo, c1)
	createMasterCardForTest(t, ctx, repo, c2)

	var n int64
	err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		var txErr error
		n, txErr = repo.DeleteManyTx(ctx, tx, []domain.MasterCardID{domain.MasterCardID(c0.ID), domain.MasterCardID(c1.ID), domain.MasterCardID(uuid.NewString())})
		return txErr
	})
	require.NoError(t, err)
	require.Equal(t, int64(2), n, "only the two existing ids count toward the delete")

	stored, err := repo.ListByMasterCardgroup(ctx, mcg.ID)
	require.NoError(t, err)
	require.Len(t, stored, 1)
	require.Equal(t, c2.ID, stored[0].ID)
}

func TestMasterCardRepository_FindByMasterCardgroupAndFront(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "FindByFront-Group")
	other := insertMCGForCardTest(t, ctx, "FindByFront-Other")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	card := newMasterCard(string(mcg.ID), "FindByFront-Cat", "cat-back", 0)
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

func TestMasterCardRepository_FindByID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "MCFindByID-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	card := newMasterCard(string(mcg.ID), "MCFindByID-front", "back", 5)
	createMasterCardForTest(t, ctx, repo, card)

	got, err := repo.FindByID(ctx, card.ID)
	require.NoError(t, err)
	require.Equal(t, card.ID, got.ID)
	require.Equal(t, mcg.ID, got.MasterCardgroupID)
	require.Equal(t, domain.CardText("MCFindByID-front"), got.Front)
	require.Equal(t, 5, got.Position)

	_, err = repo.FindByID(ctx, domain.MasterCardID(uuid.NewString()))
	require.ErrorIs(t, err, repository.ErrNotFound)
}

func TestMasterCardRepository_Delete(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "Delete-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	card := newMasterCard(string(mcg.ID), "Delete-front", "back", 0)
	createMasterCardForTest(t, ctx, repo, card)

	stored, err := repo.ListByMasterCardgroup(ctx, mcg.ID)
	require.NoError(t, err)
	require.Len(t, stored, 1)

	require.NoError(t, repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error { return repo.DeleteTx(ctx, tx, card.ID) }))

	after, err := repo.ListByMasterCardgroup(ctx, mcg.ID)
	require.NoError(t, err)
	require.Empty(t, after)

	err = repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error { return repo.DeleteTx(ctx, tx, domain.MasterCardID(uuid.NewString())) })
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
