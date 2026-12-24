package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
)

func newCardgroup(ownerID, name string) *domain.Cardgroup {
	now := time.Now().UTC()
	return &domain.Cardgroup{
		ID:        domain.CardgroupID(uuid.NewString()),
		OwnerID:   domain.UserID(ownerID),
		Name:      domain.CardgroupName(name),
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func TestCardgroupRepository_FindByIDs_PartialMissing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardgroupRepository(testDB.GORM)

	cg1 := newCardgroup(ownerID, "A")
	cg2 := newCardgroup(ownerID, "B")
	seedCardgroup(t, ctx, cg1)
	seedCardgroup(t, ctx, cg2)

	missing := uuid.NewString()
	got, err := repo.FindByIDs(ctx, []string{string(cg1.ID), missing, string(cg2.ID)})
	require.NoError(t, err)
	require.Len(t, got, 2)
	require.NotNil(t, got[string(cg1.ID)])
	require.NotNil(t, got[string(cg2.ID)])
	require.NotContains(t, got, missing)
}

func TestCardgroupRepository_Update_NameOnly(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardgroupRepository(testDB.GORM)

	cg := newCardgroup(ownerID, "Original")
	seedCardgroup(t, ctx, cg)
	before, err := repo.FindByID(ctx, cg.ID)
	require.NoError(t, err)

	time.Sleep(5 * time.Millisecond)

	newName := domain.CardgroupName("Renamed")
	got, err := repo.Update(ctx, cg.ID, repository.CardgroupUpdate{Name: &newName})
	require.NoError(t, err)
	require.Equal(t, "Renamed", got.Name.String())
	require.True(t, got.UpdatedAt.After(before.UpdatedAt),
		"updated_at should advance from the database value set at insertion")
}

func TestCardgroupRepository_Update_EmptyPatchReturnsCurrent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardgroupRepository(testDB.GORM)

	cg := newCardgroup(ownerID, "Stable")
	seedCardgroup(t, ctx, cg)

	before, err := repo.FindByID(ctx, cg.ID)
	require.NoError(t, err)

	after, err := repo.Update(ctx, cg.ID, repository.CardgroupUpdate{})
	require.NoError(t, err)
	require.Equal(t, before.UpdatedAt.UnixNano(), after.UpdatedAt.UnixNano(),
		"empty patch must not bump updated_at")
	require.Equal(t, before.Name, after.Name)
}

func TestCardgroupRepository_Update_NotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewCardgroupRepository(testDB.GORM)

	name := domain.CardgroupName("ghost")
	_, err := repo.Update(ctx, domain.CardgroupID(uuid.NewString()), repository.CardgroupUpdate{Name: &name})
	require.True(t, errors.Is(err, repository.ErrNotFound),
		"want ErrNotFound, got %v", err)
}

func TestCardgroupRepository_Delete_Success(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardgroupRepository(testDB.GORM)

	cg := newCardgroup(ownerID, "To Delete")
	seedCardgroup(t, ctx, cg)

	require.NoError(t, repo.Delete(ctx, cg.ID))

	_, err := repo.FindByID(ctx, cg.ID)
	require.True(t, errors.Is(err, repository.ErrNotFound),
		"deleted cardgroup should not be found")
}

func TestCardgroupRepository_Delete_NotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewCardgroupRepository(testDB.GORM)

	err := repo.Delete(ctx, domain.CardgroupID(uuid.NewString()))
	require.True(t, errors.Is(err, repository.ErrNotFound),
		"want ErrNotFound for non-existent id, got %v", err)
}

func TestCardgroupRepository_OnUserDeleteCascade(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardgroupRepository(testDB.GORM)

	cg := newCardgroup(ownerID, "Will Cascade")
	seedCardgroup(t, ctx, cg)

	sqlDB := sqlDBHandle(t)
	_, err := sqlDB.ExecContext(ctx, `DELETE FROM auth.users WHERE id = $1`, ownerID)
	require.NoError(t, err)

	_, err = repo.FindByID(ctx, cg.ID)
	require.True(t, errors.Is(err, repository.ErrNotFound),
		"cardgroup should be gone after cascade delete of owning user")
}

func insertNamedCardgroups(t *testing.T, ctx context.Context, ownerID string, names []string) []*domain.Cardgroup {
	t.Helper()
	repo := repository.NewCardgroupRepository(testDB.GORM)
	cgs := make([]*domain.Cardgroup, len(names))
	for i, name := range names {
		now := time.Now().UTC().Add(time.Duration(i) * time.Millisecond)
		cg := &domain.Cardgroup{
			ID:        domain.CardgroupID(uuid.NewString()),
			OwnerID:   domain.UserID(ownerID),
			Name:      domain.CardgroupName(name),
			CreatedAt: now,
		}
		seedCardgroup(t, ctx, cg)
		persisted, err := repo.FindByID(ctx, cg.ID)
		require.NoError(t, err)
		cgs[i] = persisted
	}
	return cgs
}

// Parallel tests can leave unrelated rows in the shared database.
func pickOwnerCardgroups(got []*domain.Cardgroup, expectIDs map[string]struct{}) []*domain.Cardgroup {
	out := make([]*domain.Cardgroup, 0, len(expectIDs))
	for _, cg := range got {
		if _, ok := expectIDs[string(cg.ID)]; ok {
			out = append(out, cg)
		}
	}
	return out
}

func TestCardgroupRepo_FindPageByOwner_Cursor_UpdatedAtTie_TupleComparison(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardgroupRepository(testDB.GORM)

	cgs := insertNamedCardgroups(t, ctx, ownerID, []string{"older", "tie-a", "tie-b"})
	// A single UPDATE gives both rows the same now() in the trigger.
	time.Sleep(5 * time.Millisecond)
	require.NoError(t, testDB.GORM.WithContext(ctx).Exec(
		"UPDATE cardgroups SET name = name WHERE id IN (?, ?)", string(cgs[1].ID), string(cgs[2].ID),
	).Error)
	want := map[string]struct{}{string(cgs[0].ID): {}, string(cgs[1].ID): {}, string(cgs[2].ID): {}}

	all, err := repo.FindPageByOwner(ctx, domain.UserID(ownerID), nil, 100, nil)
	require.NoError(t, err)
	mine := pickOwnerCardgroups(all, want)
	require.Len(t, mine, 3)
	require.True(t, mine[0].UpdatedAt.Equal(mine[1].UpdatedAt), "sanity: the two tied rows share updated_at")
	require.Greater(t, mine[0].ID, mine[1].ID, "an updated_at tie falls back to id DESC")
	require.Equal(t, cgs[0].ID, mine[2].ID, "the untouched row has the oldest updated_at")

	ua := mine[0].UpdatedAt
	cursor := &repository.CardgroupCursor{ID: string(mine[0].ID), UpdatedAt: &ua}
	pageAfter, err := repo.FindPageByOwner(ctx, domain.UserID(ownerID), cursor, 100, nil)
	require.NoError(t, err)
	myAfter := pickOwnerCardgroups(pageAfter, want)
	require.Len(t, myAfter, 2, "tuple compare must not skip the second tie row")
	require.Equal(t, mine[1].ID, myAfter[0].ID, "second tie row must come next")
	require.Equal(t, cgs[0].ID, myAfter[1].ID)
}

func TestCardgroupRepo_FindPageByOwner_NegativeFirstClampedToZero(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardgroupRepository(testDB.GORM)

	insertNamedCardgroups(t, ctx, ownerID, []string{"x"})

	got, err := repo.FindPageByOwner(
		ctx, domain.UserID(ownerID), nil, -10, nil,
	)
	require.NoError(t, err)
	require.Empty(t, got, "negative first must clamp to 0 and short-circuit")
}
