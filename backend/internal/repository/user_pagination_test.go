package repository_test

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"backend/internal/repository"
)

// The handle_new_user trigger creates the public.users row.
// Backdating created_at also refreshes updated_at via a trigger, which these tests can ignore.
func insertUserWithName(t *testing.T, ctx context.Context, displayName string, createdAt time.Time) string {
	t.Helper()
	id := insertAuthUser(t, ctx)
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

// Postgres rounds timestamps, so the expected order needs the stored values.
func expectedListOrder(t *testing.T, ctx context.Context, ids []string) []string {
	t.Helper()
	type row struct {
		id        string
		createdAt time.Time
	}
	rows := make([]row, len(ids))
	for i, id := range ids {
		created, _ := userTimestamps(t, ctx, id)
		rows[i] = row{id: id, createdAt: created}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if !rows[i].createdAt.Equal(rows[j].createdAt) {
			return rows[i].createdAt.After(rows[j].createdAt)
		}
		return rows[i].id < rows[j].id
	})
	out := make([]string, len(rows))
	for i, u := range rows {
		out[i] = u.id
	}
	return out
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

func TestUserPagination_ForwardPageOne(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewUserRepository(testDB.GORM)

	tag := "fwd1-" + uuid.NewString()
	now := time.Now().UTC().Truncate(time.Microsecond)
	ids := make([]string, 5)
	for i := 0; i < 5; i++ {
		ids[i] = insertUserWithName(t, ctx, tag+"-"+uuidShort(),
			now.Add(time.Duration(i)*time.Hour))
	}

	want := expectedListOrder(t, ctx, ids)

	got, err := repo.ListPage(ctx, nil, 3, ptrStr(tag))
	require.NoError(t, err)
	total, err := repo.CountMatching(ctx, ptrStr(tag))
	require.NoError(t, err)
	require.Equal(t, int64(5), total)
	require.Len(t, got, 3)
	require.Equal(t, want[0], string(got[0].ID))
	require.Equal(t, want[1], string(got[1].ID))
	require.Equal(t, want[2], string(got[2].ID))
}

func TestUserPagination_ForwardPageTwo(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewUserRepository(testDB.GORM)

	tag := "fwd2-" + uuid.NewString()
	now := time.Now().UTC().Truncate(time.Microsecond)
	ids := make([]string, 5)
	for i := 0; i < 5; i++ {
		ids[i] = insertUserWithName(t, ctx, tag+"-"+uuidShort(),
			now.Add(time.Duration(i)*time.Hour))
	}

	want := expectedListOrder(t, ctx, ids)

	page1, err := repo.ListPage(ctx, nil, 2, ptrStr(tag))
	require.NoError(t, err)
	require.Len(t, page1, 2)
	require.Equal(t, want[0], string(page1[0].ID))
	require.Equal(t, want[1], string(page1[1].ID))

	cursor, err := repo.FindCursor(ctx, string(page1[1].ID))
	require.NoError(t, err)
	page2, err := repo.ListPage(ctx, cursor, 2, ptrStr(tag))
	require.NoError(t, err)
	require.Len(t, page2, 2)
	require.Equal(t, want[2], string(page2[0].ID))
	require.Equal(t, want[3], string(page2[1].ID))
}

func TestUserPagination_SearchSubstring(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewUserRepository(testDB.GORM)

	// The UUID suffix prevents matches against rows from other tests.
	needle := "Needle" + onlyHex(uuid.NewString())
	// The tag distinguishes these rows if another test happens to use the same needle.
	tag := "Tag" + onlyHex(uuid.NewString())

	type row struct {
		body  string
		match bool
	}
	rows := []row{
		{"row1-" + needle + "-alice", true},
		{"row2-" + flipCase(needle) + "-bob", true},
		{"row3-prefix" + needle + "suffix-carol", true},
		{"row4-bob", false},
		{"row5-eve", false},
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	for i, r := range rows {
		insertUserWithName(t, ctx, r.body+tag, now.Add(time.Duration(i)*time.Hour))
	}

	got, err := repo.ListPage(ctx, nil, 10, &needle)
	require.NoError(t, err)
	total, err := repo.CountMatching(ctx, &needle)
	require.NoError(t, err)
	require.Equal(t, int64(3), total)
	require.Len(t, got, 3)

	gotNames := map[string]bool{}
	for _, u := range got {
		require.NotNil(t, u.DisplayName)
		gotNames[string(*u.DisplayName)] = true
	}
	for _, r := range rows {
		full := r.body + tag
		if r.match {
			require.True(t, gotNames[full],
				"expected %q in result", full)
		} else {
			require.False(t, gotNames[full],
				"%q should be excluded", full)
		}
	}
}

func TestUserPagination_SearchEscapesPercentLiteral(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewUserRepository(testDB.GORM)

	marker := "pctesc" + onlyHex(uuid.NewString())
	now := time.Now().UTC().Truncate(time.Microsecond)
	insertUserWithName(t, ctx, marker+"100%legit", now)
	insertUserWithName(t, ctx, marker+"99reasons", now.Add(time.Hour))
	insertUserWithName(t, ctx, marker+"100reasons", now.Add(2*time.Hour))

	q := marker + "100%"
	got, err := repo.ListPage(ctx, nil, 10, &q)
	require.NoError(t, err)
	total, err := repo.CountMatching(ctx, &q)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, got, 1)
	require.NotNil(t, got[0].DisplayName)
	require.Equal(t, marker+"100%legit", string(*got[0].DisplayName))
}

func TestUserRepository_FindCursor_ReturnsCreatedAt(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	repo := repository.NewUserRepository(testDB.GORM)
	createdAt := time.Now().UTC().Truncate(time.Microsecond)
	id := insertUserAt(t, ctx, createdAt)

	cursor, err := repo.FindCursor(ctx, id)
	require.NoError(t, err)
	require.Equal(t, id, cursor.ID)
	require.True(t, cursor.CreatedAt.Equal(createdAt))
}

func TestUserRepository_FindCursor_NotFound(t *testing.T) {
	t.Parallel()
	repo := repository.NewUserRepository(testDB.GORM)

	_, err := repo.FindCursor(t.Context(), uuid.NewString())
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

func TestUserPagination_ZeroPageReturnsTotal(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewUserRepository(testDB.GORM)

	tag := "_zero_" + uuid.NewString()
	now := time.Now().UTC().Truncate(time.Microsecond)
	for i := 0; i < 5; i++ {
		insertUserWithName(t, ctx, "u"+tag, now.Add(time.Duration(i)*time.Second))
	}

	q := tag
	users, err := repo.ListPage(ctx, nil, 0, &q)
	require.NoError(t, err)
	total, err := repo.CountMatching(ctx, &q)
	require.NoError(t, err)
	require.NotNil(t, users)
	require.Empty(t, users)
	require.Equal(t, int64(5), total)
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

func TestUserPagination_BlankSearchTreatedAsNoFilter(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewUserRepository(testDB.GORM)

	insertUserAt(t, ctx, time.Now().UTC().Truncate(time.Microsecond))

	blank := "   "
	_, err := repo.ListPage(ctx, nil, 1, &blank)
	require.NoError(t, err)
	total, err := repo.CountMatching(ctx, &blank)
	require.NoError(t, err)
	require.GreaterOrEqual(t, total, int64(1),
		"blank search must not zero out totalCount")
}

func uuidShort() string {
	return uuid.NewString()[:8]
}

// Search tokens need to stay contiguous and free of LIKE wildcards.
func onlyHex(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '-' {
			out = append(out, c)
		}
	}
	return string(out)
}

func flipCase(s string) string {
	out := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z':
			out[i] = c - 32
		case c >= 'A' && c <= 'Z':
			out[i] = c + 32
		default:
			out[i] = c
		}
	}
	return string(out)
}

func ptrStr(s string) *string { return &s }
