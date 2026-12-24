package repository_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
)

func insertPublishedMCG(t *testing.T, ctx context.Context, name string, sortOrder int) *domain.MasterCardgroup {
	t.Helper()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)
	m := newMasterCardgroupMinimal(name)
	m.Status = domain.MasterStatusPublished
	m.SortOrder = sortOrder
	createMasterCardgroupForTest(t, ctx, repo, m)
	return m
}

func insertCatalogVisibleMCG(t *testing.T, ctx context.Context, name string, sortOrder int) *domain.MasterCardgroup {
	t.Helper()
	m := insertPublishedMCG(t, ctx, name, sortOrder)
	insertMasterCards(t, ctx, string(m.ID), 1)
	return m
}

func insertDraftMCG(t *testing.T, ctx context.Context, name string) *domain.MasterCardgroup {
	t.Helper()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)
	m := newMasterCardgroupMinimal(name)
	m.Status = domain.MasterStatusDraft
	createMasterCardgroupForTest(t, ctx, repo, m)
	return m
}

func insertMasterCards(t *testing.T, ctx context.Context, masterCardgroupID string, n int) {
	t.Helper()
	cardRepo := repository.NewMasterCardRepository(testDB.GORM)
	for i := 0; i < n; i++ {
		c := &domain.MasterCard{
			MasterCardgroupID: domain.MasterCardgroupID(masterCardgroupID),
			CardFace: domain.CardFace{
				Front: domain.CardText("front-" + uuid.NewString()),
				Back:  domain.CardText("back"),
			},
			Position: i,
		}
		createMasterCardForTest(t, ctx, cardRepo, c)
	}
}

func catalogIDs(items []*repository.MasterCatalogItem) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = string(it.Cardgroup.ID)
	}
	return out
}

// Parallel tests share the database and can add unrelated rows.
func filterCatalogByIDs(items []*repository.MasterCatalogItem, want []string) []*repository.MasterCatalogItem {
	set := make(map[string]struct{}, len(want))
	for _, id := range want {
		set[id] = struct{}{}
	}
	out := make([]*repository.MasterCatalogItem, 0, len(want))
	for _, it := range items {
		if _, ok := set[string(it.Cardgroup.ID)]; ok {
			out = append(out, it)
		}
	}
	return out
}

func TestCatalogVisibility_SQLMatchesDomainRule(t *testing.T) {
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	for _, status := range []domain.MasterCardgroupStatus{domain.MasterStatusDraft, domain.MasterStatusPublished} {
		for _, cardCount := range []int{0, 1, 2} {
			t.Run(fmt.Sprintf("%s/%d", status, cardCount), func(t *testing.T) {
				name := "Visibility " + uuid.NewString()
				m := newMasterCardgroupMinimal(name)
				m.Status = status
				m.IsDefaultStarter = true
				createMasterCardgroupForTest(t, ctx, repo, m)
				insertMasterCards(t, ctx, string(m.ID), cardCount)

				visible := m.IsCatalogVisible(cardCount)
				wantIDs := []string{}
				if visible {
					wantIDs = append(wantIDs, string(m.ID))
				}
				page, err := repo.FindPublishedPage(ctx, nil, repository.PageCap, &name)
				require.NoError(t, err)
				total, err := repo.CountPublished(ctx, &name)
				require.NoError(t, err)
				require.Equal(t, wantIDs, catalogIDs(page))
				require.Equal(t, int64(len(wantIDs)), total)

				checkLookup := func(got *domain.MasterCardgroup, err error) {
					t.Helper()
					if visible {
						require.NoError(t, err)
						require.NotNil(t, got)
						require.Equal(t, m.ID, got.ID)
					} else {
						require.ErrorIs(t, err, repository.ErrNotFound)
						require.Nil(t, got)
					}
				}
				checkLookup(repo.FindPublishedByID(ctx, m.ID))

				tx := testDB.GORM.WithContext(ctx).Begin()
				require.NoError(t, tx.Error)
				defer tx.Rollback()
				checkLookup(repo.FindPublishedByIDTx(ctx, repository.NewTxForTest(tx), m.ID))

				starters, err := repo.ListPublishedDefaultStartersTx(ctx, repository.NewTxForTest(tx))
				require.NoError(t, err)
				ours := filterMasterCardgroupsByIDs(starters, []string{string(m.ID)})
				require.Len(t, ours, len(wantIDs))
			})
		}
	}

	missing := uuid.NewString()
	_, err := repo.FindPublishedByID(ctx, domain.MasterCardgroupID(missing))
	require.ErrorIs(t, err, repository.ErrNotFound)
	tx := testDB.GORM.WithContext(ctx).Begin()
	require.NoError(t, tx.Error)
	defer tx.Rollback()
	_, err = repo.FindPublishedByIDTx(ctx, repository.NewTxForTest(tx), domain.MasterCardgroupID(missing))
	require.ErrorIs(t, err, repository.ErrNotFound)
}

func TestMasterCardgroupRepository_FindPublishedPage_CardCount(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	base := uuid.NewString()
	threeCards := insertPublishedMCG(t, ctx, "ThreeCards "+base, 1)
	insertMasterCards(t, ctx, string(threeCards.ID), 3)
	oneCard := insertCatalogVisibleMCG(t, ctx, "OneCard "+base, 2)

	page, err := repo.FindPublishedPage(ctx, nil, repository.PageCap, nil)
	require.NoError(t, err)

	ours := filterCatalogByIDs(page, []string{string(threeCards.ID), string(oneCard.ID)})
	counts := map[string]int64{}
	for _, it := range ours {
		counts[string(it.Cardgroup.ID)] = it.CardCount
	}
	require.Equal(t, int64(3), counts[string(threeCards.ID)], "deck with 3 cards reports cardCount=3")
	require.Equal(t, int64(1), counts[string(oneCard.ID)], "deck with 1 card reports cardCount=1")
}

// FOR SHARE prevents unpublishing during an import while allowing concurrent imports of the same deck.
func TestMasterCardgroupRepository_FindPublishedByIDTx_LocksRowForShare(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	pub := insertCatalogVisibleMCG(t, ctx, "LockShare "+uuid.NewString(), 1)

	tx1 := testDB.GORM.WithContext(ctx).Begin()
	require.NoError(t, tx1.Error)
	defer tx1.Rollback()
	_, err := repo.FindPublishedByIDTx(ctx, repository.NewTxForTest(tx1), pub.ID)
	require.NoError(t, err)

	tx2 := testDB.GORM.WithContext(ctx).Begin()
	require.NoError(t, tx2.Error)
	defer tx2.Rollback()
	var id string
	err = tx2.Raw("SELECT id FROM master_cardgroups WHERE id = ? FOR UPDATE NOWAIT", pub.ID).Scan(&id).Error
	require.Error(t, err, "an unpublish (FOR UPDATE) must not acquire the row while the read transaction holds FOR SHARE")

	// Without NOWAIT, a regression to FOR UPDATE would hang the test.
	tx3 := testDB.GORM.WithContext(ctx).Begin()
	require.NoError(t, tx3.Error)
	defer tx3.Rollback()
	err = tx3.Raw("SELECT id FROM master_cardgroups WHERE id = ? FOR SHARE NOWAIT", pub.ID).Scan(&id).Error
	require.NoError(t, err, "two concurrent catalog-visibility reads share the lock and do not serialise")
}

func TestMasterCardgroupRepository_FindPublishedPage_MissingCursorColumn(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	// Defaulting a missing sort order to zero could silently skip rows.
	badCursor := &repository.MasterCatalogCursor{ID: uuid.NewString()}
	_, err := repo.FindPublishedPage(ctx, badCursor, 10, nil)
	require.Error(t, err)
	require.Contains(t, err.Error(), "cursor missing sort_order column")
}
