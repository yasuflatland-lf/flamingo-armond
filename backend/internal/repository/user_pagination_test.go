package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
)

// The handle_new_user trigger creates the public.users row.
// Backdating created_at also refreshes updated_at via a trigger, which these tests can ignore.
func insertUserWithName(t *testing.T, ctx context.Context, displayName string, createdAt time.Time, ids ...string) string {
	t.Helper()
	id := uuid.NewString()
	if len(ids) > 0 {
		id = ids[0]
	}
	insertAuthUserWithID(t, ctx, id)
	sqlDB := sqlDBHandle(t)
	_, err := sqlDB.ExecContext(ctx,
		`UPDATE public.users SET display_name = $1, created_at = $2 WHERE id = $3`,
		displayName, createdAt, id,
	)
	require.NoError(t, err, "stamp display_name + created_at")
	return id
}

func insertUserAt(t *testing.T, ctx context.Context, createdAt time.Time) string {
	t.Helper()
	id := insertAuthUser(t, ctx)
	sqlDB := sqlDBHandle(t)
	_, err := sqlDB.ExecContext(ctx,
		`UPDATE public.users SET created_at = $1 WHERE id = $2`,
		createdAt, id,
	)
	require.NoError(t, err, "stamp created_at")
	return id
}

func TestUserPagination_EmptyTable(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewUserRepository(testDB.GORM)

	q := "no-such-user-xyz-" + uuid.NewString()
	users, err := repo.ListPage(ctx, nil, 10, &q)
	require.NoError(t, err)
	total, err := repo.CountMatching(ctx, &q)
	require.NoError(t, err)
	require.Equal(t, int64(0), total)
	require.NotNil(t, users)
	require.Empty(t, users)
}

func TestUserRepository_FindCursor_ReturnsCreatedAt(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	repo := repository.NewUserRepository(testDB.GORM)
	createdAt := time.Now().UTC().Truncate(time.Microsecond)
	id := insertUserAt(t, ctx, createdAt)

	cursor, err := repo.FindCursor(ctx, domain.UserID(id))
	require.NoError(t, err)
	require.Equal(t, id, cursor.ID)
	require.True(t, cursor.CreatedAt.Equal(createdAt))
}

func TestUserRepository_FindCursor_NotFound(t *testing.T) {
	t.Parallel()
	repo := repository.NewUserRepository(testDB.GORM)

	_, err := repo.FindCursor(t.Context(), domain.UserID(uuid.NewString()))
	require.ErrorIs(t, err, repository.ErrNotFound)
}

func TestUserRepository_FindCursor_MalformedID_IsNotFound(t *testing.T) {
	t.Parallel()
	repo := repository.NewUserRepository(testDB.GORM)

	_, err := repo.FindCursor(t.Context(), "not-a-uuid")
	require.ErrorIs(t, err, repository.ErrNotFound)
}

func TestUserPagination_PageCapAllowsMaxPlusOne(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewUserRepository(testDB.GORM)

	tag := "_cap_" + uuid.NewString()
	now := time.Now().UTC().Truncate(time.Microsecond)
	for i := 0; i < 101; i++ {
		insertUserWithName(t, ctx, "u"+tag, now.Add(time.Duration(i)*time.Second))
	}

	q := tag
	cards101, err := repo.ListPage(ctx, nil, 101, &q)
	require.NoError(t, err)
	total101, err := repo.CountMatching(ctx, &q)
	require.NoError(t, err)
	require.Equal(t, int64(101), total101)
	require.Len(t, cards101, 101)

	cards100, err := repo.ListPage(ctx, nil, 100, &q)
	require.NoError(t, err)
	total100, err := repo.CountMatching(ctx, &q)
	require.NoError(t, err)
	require.Equal(t, int64(101), total100)
	require.Len(t, cards100, 100)
}

func TestUserPagination_NegativeFirstClampedToZero(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewUserRepository(testDB.GORM)

	users, err := repo.ListPage(ctx, nil, -1, nil)
	require.NoError(t, err)
	require.NotNil(t, users)
	require.Empty(t, users)
}

func uuidShort() string {
	return uuid.NewString()[:8]
}
