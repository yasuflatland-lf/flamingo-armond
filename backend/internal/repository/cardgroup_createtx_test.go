package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"backend/internal/domain"
	"backend/internal/repository"
)

func TestCardgroupRepository_CreateTx(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardgroupRepository(testDB.GORM)

	cg := newCardgroup(ownerID, "CreateTx Group")
	cg.UpdatedAt = time.Unix(1, 0).UTC()

	require.NoError(t, testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.CreateTx(ctx, repository.NewTxForTest(tx), cg)
	}))

	got, err := repo.FindByID(ctx, cg.ID)
	require.NoError(t, err)
	require.Equal(t, cg.ID, got.ID)
	require.Equal(t, ownerID, string(got.OwnerID), "owner_id is persisted")
	require.Equal(t, domain.CardgroupName("CreateTx Group"), got.Name, "name is persisted")
	require.Equal(t, cg.UpdatedAt, got.UpdatedAt,
		"CreateTx must copy the database-assigned updated_at back into the aggregate")
	require.NotEqual(t, time.Unix(1, 0).UTC(), cg.UpdatedAt)
}

// A deleted owner's JWT can still authenticate after the public.users row is gone.
func TestCardgroupRepository_CreateTx_DeletedOwner_ReturnsOwnerNotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardgroupRepository(testDB.GORM)

	userRepo := repository.NewUserRepository(testDB.GORM)
	require.NoError(t, deleteAuthUserInTx(ctx, userRepo, ownerID))

	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.CreateTx(ctx, repository.NewTxForTest(tx), newCardgroup(ownerID, "Imported deck for a deleted account"))
	})
	require.ErrorIs(t, err, repository.ErrCardgroupOwnerNotFound)
	// Import reserves the not-found outcome for unpublished masters.
	require.NotErrorIs(t, err, repository.ErrNotFound)
}

func TestCardgroupRepository_CreateTx_RollsBackOnError(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardgroupRepository(testDB.GORM)

	cg := newCardgroup(ownerID, "Rollback Group")

	wantErr := context.Canceled
	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := repo.CreateTx(ctx, repository.NewTxForTest(tx), cg); err != nil {
			return err
		}
		return wantErr
	})
	require.ErrorIs(t, err, wantErr)

	_, err = repo.FindByID(ctx, cg.ID)
	require.ErrorIs(t, err, repository.ErrNotFound, "the insert was rolled back with the transaction")
}
