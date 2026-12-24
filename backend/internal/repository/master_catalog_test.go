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
	insertMasterCards(t, ctx, m.ID, 1)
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
			MasterCardgroupID: masterCardgroupID,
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
		out[i] = it.Cardgroup.ID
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
		if _, ok := set[it.Cardgroup.ID]; ok {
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
				insertMasterCards(t, ctx, m.ID, cardCount)

				visible := m.IsCatalogVisible(cardCount)
				wantIDs := []string{}
				if visible {
					wantIDs = append(wantIDs, m.ID)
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
				ours := filterMasterCardgroupsByIDs(starters, []string{m.ID})
				require.Len(t, ours, len(wantIDs))
			})
		}
	}

	missing := uuid.NewString()
	_, err := repo.FindPublishedByID(ctx, missing)
	require.ErrorIs(t, err, repository.ErrNotFound)
	tx := testDB.GORM.WithContext(ctx).Begin()
	require.NoError(t, tx.Error)
	defer tx.Rollback()
	_, err = repo.FindPublishedByIDTx(ctx, repository.NewTxForTest(tx), missing)
	require.ErrorIs(t, err, repository.ErrNotFound)
}

func TestMasterCardgroupRepository_FindPublishedPage_CardCount(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	base := uuid.NewString()
	threeCards := insertPublishedMCG(t, ctx, "ThreeCards "+base, 1)
	insertMasterCards(t, ctx, threeCards.ID, 3)
	oneCard := insertCatalogVisibleMCG(t, ctx, "OneCard "+base, 2)

	page, err := repo.FindPublishedPage(ctx, nil, repository.PageCap, nil)
	require.NoError(t, err)

	ours := filterCatalogByIDs(page, []string{threeCards.ID, oneCard.ID})
	counts := map[string]int64{}
	for _, it := range ours {
		counts[it.Cardgroup.ID] = it.CardCount
	}
	require.Equal(t, int64(3), counts[threeCards.ID], "deck with 3 cards reports cardCount=3")
	require.Equal(t, int64(1), counts[oneCard.ID], "deck with 1 card reports cardCount=1")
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

func TestMasterCardgroupRepository_FindPublishedPage_Forward(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	base := uuid.NewString()
	m1 := insertCatalogVisibleMCG(t, ctx, "Page1 "+base, 1)
	m2 := insertCatalogVisibleMCG(t, ctx, "Page2 "+base, 2)
	m3 := insertCatalogVisibleMCG(t, ctx, "Page3 "+base, 3)
	ourIDs := []string{m1.ID, m2.ID, m3.ID}

	// Without the UUID filter, rows from parallel tests could fill the first page.
	search := base

	fwd1, err := repo.FindPublishedPage(ctx, nil, 2, &search)
	require.NoError(t, err)
	ours1 := filterCatalogByIDs(fwd1, ourIDs)
	require.Equal(t, []string{m1.ID, m2.ID}, catalogIDs(ours1),
		"forward first=2 yields the two lowest sort_order rows [m1, m2]")

	afterM1 := &repository.MasterCatalogCursor{ID: m1.ID, SortOrder: &m1.SortOrder}
	fwd2, err := repo.FindPublishedPage(ctx, afterM1, repository.PageCap, &search)
	require.NoError(t, err)
	ours2 := filterCatalogByIDs(fwd2, ourIDs)
	require.Equal(t, []string{m2.ID, m3.ID}, catalogIDs(ours2),
		"forward after m1 yields [m2, m3] in sort order")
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

func TestMasterCardgroupRepository_SearchEscapesLikeMetacharacters(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	base := uuid.NewString()
	a := insertCatalogVisibleMCG(t, ctx, "pct50%"+base, 1)
	b := insertCatalogVisibleMCG(t, ctx, "pct50x"+base, 2)

	search := "50%" + base
	page, err := repo.FindPublishedPage(ctx, nil, repository.PageCap, &search)
	require.NoError(t, err)
	total, err := repo.CountPublished(ctx, &search)
	require.NoError(t, err)
	require.Equal(t, int64(1), total,
		"literal '%' search counts only the deck whose name contains '50%'+base")
	require.Equal(t, []string{a.ID}, catalogIDs(filterCatalogByIDs(page, []string{a.ID, b.ID})),
		"literal '%' search returns only deck A, not B")
}
