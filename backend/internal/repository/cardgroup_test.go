package repository_test

import (
	"context"
	"errors"
	"fmt"
	"sort"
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
	before, err := repo.FindByID(ctx, string(cg.ID))
	require.NoError(t, err)

	time.Sleep(5 * time.Millisecond)

	newName := "Renamed"
	got, err := repo.Update(ctx, string(cg.ID), repository.CardgroupUpdate{Name: &newName})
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

	before, err := repo.FindByID(ctx, string(cg.ID))
	require.NoError(t, err)

	after, err := repo.Update(ctx, string(cg.ID), repository.CardgroupUpdate{})
	require.NoError(t, err)
	require.Equal(t, before.UpdatedAt.UnixNano(), after.UpdatedAt.UnixNano(),
		"empty patch must not bump updated_at")
	require.Equal(t, before.Name, after.Name)
}

func TestCardgroupRepository_Update_NotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewCardgroupRepository(testDB.GORM)

	name := "ghost"
	_, err := repo.Update(ctx, uuid.NewString(), repository.CardgroupUpdate{Name: &name})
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

	require.NoError(t, repo.Delete(ctx, string(cg.ID)))

	_, err := repo.FindByID(ctx, string(cg.ID))
	require.True(t, errors.Is(err, repository.ErrNotFound),
		"deleted cardgroup should not be found")
}

func TestCardgroupRepository_Delete_NotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewCardgroupRepository(testDB.GORM)

	err := repo.Delete(ctx, uuid.NewString())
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

	_, err = repo.FindByID(ctx, string(cg.ID))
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
		persisted, err := repo.FindByID(ctx, string(cg.ID))
		require.NoError(t, err)
		cgs[i] = persisted
	}
	return cgs
}

func sortCardgroupsByUpdatedAt(cgs []*domain.Cardgroup) []*domain.Cardgroup {
	sorted := append([]*domain.Cardgroup(nil), cgs...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].UpdatedAt.Equal(sorted[j].UpdatedAt) {
			return sorted[i].ID > sorted[j].ID
		}
		return sorted[i].UpdatedAt.After(sorted[j].UpdatedAt)
	})
	return sorted
}

func cardgroupNameSet(cgs []*domain.Cardgroup) map[string]struct{} {
	m := make(map[string]struct{}, len(cgs))
	for _, cg := range cgs {
		m[cg.Name.String()] = struct{}{}
	}
	return m
}

func cardgroupIDSetFromSlice(cgs []*domain.Cardgroup) map[string]struct{} {
	m := make(map[string]struct{}, len(cgs))
	for _, cg := range cgs {
		m[string(cg.ID)] = struct{}{}
	}
	return m
}

func TestCardgroupRepo_FindPageByOwner_EmptyResult(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardgroupRepository(testDB.GORM)

	got, err := repo.FindPageByOwner(
		ctx, ownerID, nil, 10, nil,
	)
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Empty(t, got)

	var total int64
	require.NoError(t, testDB.GORM.WithContext(ctx).Table("cardgroups").Where("owner_id = ?", ownerID).Count(&total).Error)
	require.Equal(t, int64(0), total)
}

func TestCardgroupRepo_FindPageByOwner_ExactMatch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardgroupRepository(testDB.GORM)

	insertNamedCardgroups(t, ctx, ownerID, []string{"Exact Match", "Other Group"})

	search := "Exact Match"
	got, err := repo.FindPageByOwner(
		ctx, ownerID, nil, 10, &search,
	)
	require.NoError(t, err)
	require.Len(t, got, 1, "exactly one group should match the search term")
	require.Equal(t, "Exact Match", got[0].Name.String())
}

func TestCardgroupRepo_FindPageByOwner_PartialMatch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardgroupRepository(testDB.GORM)

	insertNamedCardgroups(t, ctx, ownerID, []string{"green apple", "apple pie", "banana"})

	search := "apple"
	got, err := repo.FindPageByOwner(
		ctx, ownerID, nil, 10, &search,
	)
	require.NoError(t, err)
	total, err := repo.CountByOwnerMatching(ctx, ownerID, &search)
	require.NoError(t, err)
	names := cardgroupNameSet(got)
	require.Contains(t, names, "green apple", "partial match should hit 'green apple'")
	require.Contains(t, names, "apple pie", "partial match should hit 'apple pie'")
	require.NotContains(t, names, "banana", "banana must not appear in apple search results")
	require.Len(t, got, 2)

	require.Equal(t, int64(2), total,
		"CountByOwnerMatching must honour the search filter, not the unfiltered total")

	var unfiltered int64
	require.NoError(t, testDB.GORM.WithContext(ctx).Table("cardgroups").Where("owner_id = ?", ownerID).Count(&unfiltered).Error)
	require.Equal(t, int64(3), unfiltered, "sanity: the owner really has 3 cardgroups")
	require.NotEqual(t, unfiltered, total,
		"filtered total must differ from the unfiltered total to prove the filter is applied")
}

func TestCardgroupRepo_FindPageByOwner_LIKEEscape(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardgroupRepository(testDB.GORM)

	insertNamedCardgroups(t, ctx, ownerID, []string{"100%", "1000"})

	search := "100%"
	got, err := repo.FindPageByOwner(
		ctx, ownerID, nil, 10, &search,
	)
	require.NoError(t, err)
	names := cardgroupNameSet(got)
	require.Contains(t, names, "100%", "literal percent must match the row named '100%%'")
	require.NotContains(t, names, "1000", "unescaped '%' would wrongly match '1000'; escaping must prevent that")
	require.Len(t, got, 1, "only one row should match the literal '100%%' search")
}

func TestCardgroupRepo_FindPageByOwner_CrossTenant(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerA := insertAuthUser(t, ctx)
	ownerB := insertAuthUser(t, ctx)
	repo := repository.NewCardgroupRepository(testDB.GORM)

	insertNamedCardgroups(t, ctx, ownerA, []string{"shared name", "only A"})
	insertNamedCardgroups(t, ctx, ownerB, []string{"shared name", "only B"})

	gotB, err := repo.FindPageByOwner(
		ctx, ownerB, nil, 20, nil,
	)
	require.NoError(t, err)
	idsB := cardgroupIDSetFromSlice(gotB)

	gotA, err := repo.FindPageByOwner(
		ctx, ownerA, nil, 20, nil,
	)
	require.NoError(t, err)

	for _, cgA := range gotA {
		require.NotContains(t, idsB, string(cgA.ID),
			"ownerA's cardgroup %q must not appear in ownerB's page results", cgA.Name.String())
	}

	var totalB int64
	require.NoError(t, testDB.GORM.WithContext(ctx).Table("cardgroups").Where("owner_id = ?", ownerB).Count(&totalB).Error)
	require.Equal(t, int64(2), totalB)
}

func TestCardgroupRepo_FindPageByOwner_PlusOneFetch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardgroupRepository(testDB.GORM)

	names := make([]string, 5)
	for i := range names {
		names[i] = fmt.Sprintf("cg-%02d", i)
	}
	cgs := insertNamedCardgroups(t, ctx, ownerID, names)

	got, err := repo.FindPageByOwner(
		ctx, ownerID, nil, 3, nil,
	)
	require.NoError(t, err)
	require.Len(t, got, 3,
		"first=3 must return exactly 3 rows so the usecase can detect hasNextPage")

	for _, cg := range got {
		require.Equal(t, ownerID, string(cg.OwnerID))
	}
	expected := sortCardgroupsByUpdatedAt(cgs)
	for i, cg := range got {
		require.Equal(t, expected[i].ID, cg.ID, "rows must be in updated_at DESC, id DESC order")
	}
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

func TestCardgroupRepo_FindPageByOwner_UpdatedAt_Desc(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardgroupRepository(testDB.GORM)

	cgs := insertNamedCardgroups(t, ctx, ownerID, []string{"first", "second", "third"})

	time.Sleep(5 * time.Millisecond)
	updated := "second updated"
	updatedCG, err := repo.Update(ctx, string(cgs[1].ID), repository.CardgroupUpdate{Name: &updated})
	require.NoError(t, err)
	cgs[1] = updatedCG

	want := map[string]struct{}{string(cgs[0].ID): {}, string(cgs[1].ID): {}, string(cgs[2].ID): {}}
	got, err := repo.FindPageByOwner(ctx, ownerID, nil, 100, nil)
	require.NoError(t, err)
	mine := pickOwnerCardgroups(got, want)
	require.Len(t, mine, 3)
	expected := sortCardgroupsByUpdatedAt(cgs)
	require.Equal(t, cgs[1].ID, expected[0].ID, "sanity: the bumped row has the latest updated_at")
	for i := range mine {
		require.Equal(t, expected[i].ID, mine[i].ID, "rows must be in updated_at DESC, id DESC order")
	}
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

	all, err := repo.FindPageByOwner(ctx, ownerID, nil, 100, nil)
	require.NoError(t, err)
	mine := pickOwnerCardgroups(all, want)
	require.Len(t, mine, 3)
	require.True(t, mine[0].UpdatedAt.Equal(mine[1].UpdatedAt), "sanity: the two tied rows share updated_at")
	require.Greater(t, mine[0].ID, mine[1].ID, "an updated_at tie falls back to id DESC")
	require.Equal(t, cgs[0].ID, mine[2].ID, "the untouched row has the oldest updated_at")

	ua := mine[0].UpdatedAt
	cursor := &repository.CardgroupCursor{ID: string(mine[0].ID), UpdatedAt: &ua}
	pageAfter, err := repo.FindPageByOwner(ctx, ownerID, cursor, 100, nil)
	require.NoError(t, err)
	myAfter := pickOwnerCardgroups(pageAfter, want)
	require.Len(t, myAfter, 2, "tuple compare must not skip the second tie row")
	require.Equal(t, mine[1].ID, myAfter[0].ID, "second tie row must come next")
	require.Equal(t, cgs[0].ID, myAfter[1].ID)
}

func TestCardgroupRepo_FindPageByOwner_EmptySearchTreatedAsNil(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardgroupRepository(testDB.GORM)

	cgs := insertNamedCardgroups(t, ctx, ownerID, []string{"x", "y"})
	want := map[string]struct{}{string(cgs[0].ID): {}, string(cgs[1].ID): {}}

	whitespace := "   "
	got, err := repo.FindPageByOwner(
		ctx, ownerID, nil, 100, &whitespace,
	)
	require.NoError(t, err)
	mine := pickOwnerCardgroups(got, want)
	require.Len(t, mine, 2,
		"all-whitespace search must NOT filter results (treated as no search)")
}

func TestCardgroupRepo_FindPageByOwner_FirstZero(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardgroupRepository(testDB.GORM)

	insertNamedCardgroups(t, ctx, ownerID, []string{"x", "y"})

	got, err := repo.FindPageByOwner(
		ctx, ownerID, nil, 0, nil,
	)
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Empty(t, got, "first=0 must short-circuit to an empty slice")
	total, err := repo.CountByOwnerMatching(ctx, ownerID, nil)
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
}

func TestCardgroupRepo_FindPageByOwner_NegativeFirstClampedToZero(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardgroupRepository(testDB.GORM)

	insertNamedCardgroups(t, ctx, ownerID, []string{"x"})

	got, err := repo.FindPageByOwner(
		ctx, ownerID, nil, -10, nil,
	)
	require.NoError(t, err)
	require.Empty(t, got, "negative first must clamp to 0 and short-circuit")
}
