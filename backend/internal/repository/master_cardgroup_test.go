package repository_test

// The test connection bypasses RLS, and master_cardgroups has no owner_id.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
)

func createMasterCardgroupForTest(t *testing.T, ctx context.Context, repo repository.MasterCardgroupRepository, m *domain.MasterCardgroup) {
	t.Helper()
	require.NoError(t, repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error { return repo.CreateTx(ctx, tx, m) }))
}

func newMasterCardgroup(name string) *domain.MasterCardgroup {
	now := time.Now().UTC()
	desc := "Test description"
	ver := 2
	sortOrder := 3
	status := string(domain.MasterStatusPublished)
	isStarter := true
	return &domain.MasterCardgroup{
		ID:               uuid.NewString(),
		Name:             domain.CardgroupName(name),
		Description:      domain.DescriptionFromPtr(&desc),
		Version:          ver,
		Status:           domain.MasterCardgroupStatus(status),
		IsDefaultStarter: isStarter,
		SortOrder:        sortOrder,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
}

func newMasterCardgroupMinimal(name string) *domain.MasterCardgroup {
	now := time.Now().UTC()
	return &domain.MasterCardgroup{
		ID:               uuid.NewString(),
		Name:             domain.CardgroupName(name),
		Description:      domain.Description{},
		Version:          1,
		Status:           domain.MasterStatusDraft,
		IsDefaultStarter: false,
		SortOrder:        0,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
}

func TestMasterCardgroupRepository_CreateAndFindByID_AllFields(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	m := newMasterCardgroup("All Fields " + uuid.NewString())
	m.UpdatedAt = time.Unix(1, 0).UTC()
	require.NoError(t, repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error { return repo.CreateTx(ctx, tx, m) }))

	got, err := repo.FindByID(ctx, m.ID)
	require.NoError(t, err)

	require.Equal(t, m.ID, got.ID)
	require.Equal(t, m.Name.String(), got.Name.String())
	require.NotNil(t, got.Description.Ptr())
	require.Equal(t, *m.Description.Ptr(), *got.Description.Ptr())
	require.Equal(t, m.Version, got.Version)
	require.Equal(t, m.Status, got.Status)
	require.Equal(t, m.IsDefaultStarter, got.IsDefaultStarter)
	require.Equal(t, m.SortOrder, got.SortOrder)
	require.False(t, got.CreatedAt.IsZero())
	require.False(t, got.UpdatedAt.IsZero())
	require.Equal(t, m.UpdatedAt, got.UpdatedAt,
		"Create must copy the database-assigned updated_at back into the aggregate")
	require.NotEqual(t, time.Unix(1, 0).UTC(), m.UpdatedAt)
}

func TestMasterCardgroupRepository_CreateAndFindByID_NullOptionalFields(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	m := newMasterCardgroupMinimal("Nil Fields " + uuid.NewString())
	require.NoError(t, repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error { return repo.CreateTx(ctx, tx, m) }))

	got, err := repo.FindByID(ctx, m.ID)
	require.NoError(t, err)

	require.Equal(t, m.ID, got.ID)
	require.Equal(t, m.Name.String(), got.Name.String())
	require.Nil(t, got.Description.Ptr())
	require.Equal(t, 1, got.Version)
	require.Equal(t, domain.MasterStatusDraft, got.Status)
	require.False(t, got.IsDefaultStarter)
	require.Equal(t, 0, got.SortOrder)
}

func TestMasterCardgroupRepository_FindByID_NotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	_, err := repo.FindByID(ctx, uuid.NewString())
	require.True(t, errors.Is(err, repository.ErrNotFound),
		"want ErrNotFound, got %v", err)
}

func TestMasterCardgroupRepository_EnsureByName_Idempotent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	name := "Ensure Idempotent " + uuid.NewString()

	now := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	first, err := repo.EnsureByName(ctx, name, now)
	require.NoError(t, err)
	require.NotEmpty(t, first.ID)
	require.Equal(t, name, first.Name.String())
	require.True(t, now.Equal(first.CreatedAt), "first call must use the supplied creation time")
	require.False(t, first.UpdatedAt.IsZero(),
		"EnsureByName must return the database-assigned updated_at")

	second, err := repo.EnsureByName(ctx, name, now.Add(time.Hour))
	require.NoError(t, err)
	require.Equal(t, first.ID, second.ID, "second call must return the same ID")
	require.True(t, now.Equal(second.CreatedAt), "second call must preserve the stored creation time")
	stored, err := repo.FindByID(ctx, first.ID)
	require.NoError(t, err)
	require.True(t, now.Equal(stored.CreatedAt), "the stored creation time must remain unchanged")

	require.Equal(t, 1, first.Version)
	require.Equal(t, domain.MasterStatusDraft, first.Status)
	require.False(t, first.IsDefaultStarter)
	require.Equal(t, 0, first.SortOrder)
}

func TestMasterCardgroupRepository_EnsureByName_DifferentNames_DifferentIDs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	base := uuid.NewString()
	nameA := "Ensure A " + base
	nameB := "Ensure B " + base

	a, err := repo.EnsureByName(ctx, nameA, time.Now().UTC())
	require.NoError(t, err)

	b, err := repo.EnsureByName(ctx, nameB, time.Now().UTC())
	require.NoError(t, err)

	require.NotEqual(t, a.ID, b.ID, "different names must yield different IDs")
}

// The database allows up to 2,000 code points, beyond the domain grapheme limit.
func TestMasterCardgroupRepository_EnsureByName_InvalidName(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	cases := []struct {
		name         string
		input        string
		wantSentinel error
	}{
		{
			name:         "over cap",
			input:        strings.Repeat("a", domain.CardgroupNameMax+1),
			wantSentinel: domain.ErrCardgroupNameTooLong,
		},
		{
			name:         "blank",
			input:        "   ",
			wantSentinel: domain.ErrCardgroupNameRequired,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := repo.EnsureByName(ctx, tc.input, time.Now().UTC())
			require.Nil(t, got)
			require.ErrorIs(t, err, tc.wantSentinel,
				"an invalid name must surface the domain sentinel, not a database constraint error")
		})
	}
}

func TestMasterCardgroupRepository_EnsureByName_TrimsName(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	name := "Ensure Trim " + uuid.NewString()

	first, err := repo.EnsureByName(ctx, name, time.Now().UTC())
	require.NoError(t, err)
	require.Equal(t, name, first.Name.String())

	padded, err := repo.EnsureByName(ctx, "  "+name+"  ", time.Now().UTC())
	require.NoError(t, err)
	require.Equal(t, first.ID, padded.ID,
		"a whitespace-padded name must resolve to the row its trimmed form created")
}

func TestMasterCardgroupRepository_EnsureByName_Race(t *testing.T) {
	t.Parallel()
	name := "Ensure Race Master " + uuid.NewString()
	checkEnsureByNameRace(t, name, name)
}

func TestMasterCardgroupRepository_EnsureByName_Race_CaseVariants(t *testing.T) {
	t.Parallel()
	suffix := uuid.NewString()
	checkEnsureByNameRace(t, "Deck "+suffix, "DECK "+suffix)
}

func requireSingleMasterName(t *testing.T, name string) {
	t.Helper()
	var count int64
	require.NoError(t, testDB.GORM.Table("master_cardgroups").Where("lower(name) = lower(?)", name).Count(&count).Error)
	require.Equal(t, int64(1), count)
}

func checkEnsureByNameRace(t *testing.T, first, second string) {
	t.Helper()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)
	names := []string{first, second}
	workers := len(names)
	results := make([]*domain.MasterCardgroup, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = repo.EnsureByName(ctx, names[i], time.Now().UTC())
		}(i)
	}
	wg.Wait()

	for _, err := range errs {
		require.NoError(t, err)
	}
	require.NotNil(t, results[0])
	require.NotNil(t, results[1])
	require.Equal(t, results[0].ID, results[1].ID,
		"concurrent EnsureByName must produce exactly one row")
	requireSingleMasterName(t, first)
}

func TestMasterCardgroupRepository_Update_PartialPatch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	m := newMasterCardgroupMinimal("Update Patch " + uuid.NewString())
	createMasterCardgroupForTest(t, ctx, repo, m)

	sortOrder := 5
	var got *domain.MasterCardgroup
	err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		var err error
		got, err = repo.UpdateTx(ctx, tx, m.ID, repository.MasterCardgroupUpdate{
			SortOrder: &sortOrder,
		})
		return err
	})
	require.NoError(t, err)

	require.Equal(t, 5, got.SortOrder)

	require.Equal(t, m.Name.String(), got.Name.String())
	require.Equal(t, m.Version, got.Version)
	require.Equal(t, m.Status, got.Status)
	require.Nil(t, got.Description.Ptr())
	require.False(t, got.IsDefaultStarter)

	refetched, err := repo.FindByID(ctx, m.ID)
	require.NoError(t, err)
	require.Equal(t, got.Status, refetched.Status)
	require.Equal(t, got.SortOrder, refetched.SortOrder)
}

func TestMasterCardgroupRepository_Update_Property_ChangesOnlyGivenFields(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	for mask := range 16 {
		t.Run(fmt.Sprintf("fields-%04b", mask), func(t *testing.T) {
			before := newMasterCardgroup("Original " + uuid.NewString())
			before.Status = domain.MasterStatusDraft
			createMasterCardgroupForTest(t, ctx, repo, before)

			name := "Updated " + uuid.NewString()
			description := "Updated description"
			sortOrder := 0
			isStarter := false
			patch := repository.MasterCardgroupUpdate{}
			want := *before
			if mask&1 != 0 {
				patch.Name = &name
				want.Name = domain.CardgroupName(name)
			}
			if mask&2 != 0 {
				patch.Description = &description
				want.Description = domain.DescriptionFromPtr(&description)
			}
			if mask&4 != 0 {
				patch.SortOrder = &sortOrder
				want.SortOrder = sortOrder
			}
			if mask&8 != 0 {
				patch.IsDefaultStarter = &isStarter
				want.IsDefaultStarter = isStarter
			}

			err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
				_, err := repo.UpdateTx(ctx, tx, before.ID, patch)
				return err
			})
			require.NoError(t, err)
			got, err := repo.FindByID(ctx, before.ID)
			require.NoError(t, err)
			require.Equal(t, want.Name, got.Name)
			require.Equal(t, want.Description.Ptr(), got.Description.Ptr())
			require.Equal(t, want.SortOrder, got.SortOrder)
			require.Equal(t, want.IsDefaultStarter, got.IsDefaultStarter)
			require.Equal(t, want.Status, got.Status)
			require.Equal(t, want.Version, got.Version)
		})
	}
}

func TestMasterCardgroupRepository_Update_NotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	sortOrder := 5
	err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		_, err := repo.UpdateTx(ctx, tx, uuid.NewString(), repository.MasterCardgroupUpdate{
			SortOrder: &sortOrder,
		})
		return err
	})
	require.True(t, errors.Is(err, repository.ErrNotFound),
		"want ErrNotFound for non-existent id, got %v", err)
}

func TestMasterCardgroupRepository_Delete_Success(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	m := newMasterCardgroupMinimal("Delete Me " + uuid.NewString())
	createMasterCardgroupForTest(t, ctx, repo, m)

	require.NoError(t, repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error { return repo.DeleteTx(ctx, tx, m.ID) }))

	_, err := repo.FindByID(ctx, m.ID)
	require.True(t, errors.Is(err, repository.ErrNotFound),
		"deleted master cardgroup should not be found")
}

func TestMasterCardgroupRepository_Delete_NotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error { return repo.DeleteTx(ctx, tx, uuid.NewString()) })
	require.True(t, errors.Is(err, repository.ErrNotFound),
		"want ErrNotFound for non-existent id, got %v", err)
}

func TestMasterCardgroupRepository_ListPublishedDefaultStartersTx_FilterAndOrder(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	mA := newMasterCardgroupMinimal("Starter A " + uuid.NewString())
	mA.Status = domain.MasterStatusPublished
	mA.IsDefaultStarter = true
	mA.SortOrder = 2
	createMasterCardgroupForTest(t, ctx, repo, mA)
	insertMasterCards(t, ctx, mA.ID, 1)

	mB := newMasterCardgroupMinimal("Starter B " + uuid.NewString())
	mB.Status = domain.MasterStatusPublished
	mB.IsDefaultStarter = true
	mB.SortOrder = 1
	createMasterCardgroupForTest(t, ctx, repo, mB)
	insertMasterCards(t, ctx, mB.ID, 1)

	mC := newMasterCardgroupMinimal("Not Starter " + uuid.NewString())
	mC.Status = domain.MasterStatusPublished
	mC.IsDefaultStarter = false
	createMasterCardgroupForTest(t, ctx, repo, mC)
	insertMasterCards(t, ctx, mC.ID, 1)

	mD := newMasterCardgroupMinimal("Draft Starter " + uuid.NewString())
	mD.Status = domain.MasterStatusDraft
	mD.IsDefaultStarter = true
	createMasterCardgroupForTest(t, ctx, repo, mD)
	insertMasterCards(t, ctx, mD.ID, 1)

	// Giving a learner an empty deck is worse than giving them no deck.
	mE := newMasterCardgroupMinimal("Empty Starter " + uuid.NewString())
	mE.Status = domain.MasterStatusPublished
	mE.IsDefaultStarter = true
	mE.SortOrder = 3
	createMasterCardgroupForTest(t, ctx, repo, mE)

	all, err := repo.ListPublishedDefaultStartersTx(ctx, repository.NewTxForTest(testDB.GORM))
	require.NoError(t, err)

	ours := filterMasterCardgroupsByIDs(all, []string{mA.ID, mB.ID, mC.ID, mD.ID, mE.ID})

	require.Len(t, ours, 2, "only published+starter rows holding at least one card should be returned")

	ids := make([]string, len(ours))
	for i, row := range ours {
		ids[i] = row.ID
	}
	assert.Contains(t, ids, mA.ID, "published+starter+cards (a) must be in list")
	assert.Contains(t, ids, mB.ID, "published+starter+cards (b) must be in list")
	assert.NotContains(t, ids, mC.ID, "published+non-starter (c) must NOT be in list")
	assert.NotContains(t, ids, mD.ID, "draft+starter (d) must NOT be in list")
	assert.NotContains(t, ids, mE.ID, "published+starter with zero cards (e) must NOT be in list")

	require.Equal(t, mB.ID, ours[0].ID, "lower sort_order (b) must come first")
	require.Equal(t, mA.ID, ours[1].ID, "higher sort_order (a) must come second")

	insertMasterCards(t, ctx, mE.ID, 1)
	all, err = repo.ListPublishedDefaultStartersTx(ctx, repository.NewTxForTest(testDB.GORM))
	require.NoError(t, err)
	healed := filterMasterCardgroupsByIDs(all, []string{mA.ID, mB.ID, mE.ID})
	require.Equal(t, []string{mB.ID, mA.ID, mE.ID}, masterCardgroupIDs(healed),
		"restoring a card returns the starter to the seed set (self-healing)")
}

func masterCardgroupIDs(rows []*domain.MasterCardgroup) []string {
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = row.ID
	}
	return out
}

// Parallel tests can leave unrelated rows in the shared database.
func filterMasterCardgroupsByIDs(rows []*domain.MasterCardgroup, wantIDs []string) []*domain.MasterCardgroup {
	set := make(map[string]struct{}, len(wantIDs))
	for _, id := range wantIDs {
		set[id] = struct{}{}
	}
	out := make([]*domain.MasterCardgroup, 0, len(wantIDs))
	for _, row := range rows {
		if _, ok := set[row.ID]; ok {
			out = append(out, row)
		}
	}
	return out
}

func TestMasterCardgroupRepository_EnsureByName_FindsCaseVariant(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)
	suffix := uuid.NewString()
	deck := newMasterCardgroupMinimal("Deck " + suffix)
	createMasterCardgroupForTest(t, ctx, repo, deck)
	name := "DECK " + suffix
	got, err := repo.EnsureByName(ctx, name, time.Now().UTC())
	require.NoError(t, err)
	require.Equal(t, deck.ID, got.ID)
	require.Equal(t, deck.Name, got.Name)
	stored, err := repo.FindByID(ctx, deck.ID)
	require.NoError(t, err)
	require.Equal(t, deck.Name, stored.Name)
	requireSingleMasterName(t, name)
}
