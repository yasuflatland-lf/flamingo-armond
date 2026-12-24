package repository_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"backend/internal/domain"
	"backend/internal/repository"
)

func TestMasterCardgroupRepository_FindPageAnyStatus_TotalIncludesDraftAndPublished(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	base := uuid.NewString()
	insertPublishedMCG(t, ctx, "AdminCount Pub "+base, 1)
	insertDraftMCG(t, ctx, "AdminCount Draft "+base)

	search := base
	_, err := repo.FindPageAnyStatus(ctx, nil, repository.PageCap, &search)
	require.NoError(t, err)
	total, err := repo.CountAnyStatus(ctx, &search)
	require.NoError(t, err)
	require.Equal(t, int64(2), total,
		"CountAnyStatus must count both draft and published rows")
}

func TestMasterCardgroupRepository_FindPageAnyStatus_TotalSearchFilter(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	base := uuid.NewString()
	insertDraftMCG(t, ctx, "AdminFilter Match "+base)
	insertDraftMCG(t, ctx, "AdminFilter NoMatch "+uuid.NewString())

	search := "AdminFilter Match " + base
	_, err := repo.FindPageAnyStatus(ctx, nil, repository.PageCap, &search)
	require.NoError(t, err)
	total, err := repo.CountAnyStatus(ctx, &search)
	require.NoError(t, err)
	require.Equal(t, int64(1), total, "search filters the total by name ILIKE")
}

func TestMasterCardgroupRepository_CountCards_ZeroWhenEmpty(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	m := insertDraftMCG(t, ctx, "CountCards Empty "+uuid.NewString())

	total, err := repo.CountCards(ctx, m.ID)
	require.NoError(t, err)
	require.Equal(t, int64(0), total, "cardgroup with no cards must return 0")
}

func TestMasterCardgroupRepository_CountCards_CountsOwnedCards(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	m := insertDraftMCG(t, ctx, "CountCards Owned "+uuid.NewString())
	insertMasterCards(t, ctx, m.ID, 5)

	other := insertDraftMCG(t, ctx, "CountCards Other "+uuid.NewString())
	insertMasterCards(t, ctx, other.ID, 2)

	total, err := repo.CountCards(ctx, m.ID)
	require.NoError(t, err)
	require.Equal(t, int64(5), total,
		"CountCards must return the card count scoped to the given cardgroup")
}

func TestMasterCardgroupRepository_FindPageAnyStatus_DraftVisible(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	base := uuid.NewString()
	pub := insertPublishedMCG(t, ctx, "AdminPage Pub "+base, 1)
	draft := insertDraftMCG(t, ctx, "AdminPage Draft "+base)
	ourIDs := []string{pub.ID, draft.ID}

	search := base
	page, err := repo.FindPageAnyStatus(ctx, nil, repository.PageCap, &search)
	require.NoError(t, err)

	ours := filterCatalogByIDs(page, ourIDs)
	ids := catalogIDs(ours)
	require.Contains(t, ids, pub.ID, "published row must appear in admin page")
	require.Contains(t, ids, draft.ID, "draft row must appear in admin page")
}

func TestMasterCardgroupRepository_FindPageAnyStatus_OrderBySortOrder(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	base := uuid.NewString()
	m1 := insertPublishedMCG(t, ctx, "AdminOrder1 "+base, 10)
	m2 := insertDraftMCG(t, ctx, "AdminOrder2 "+base)
	m2SortOrder := 20
	err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		_, err := repo.UpdateTx(ctx, tx, m2.ID, repository.MasterCardgroupUpdate{
			SortOrder: &m2SortOrder,
		})
		return err
	})
	require.NoError(t, err)
	m3 := insertPublishedMCG(t, ctx, "AdminOrder3 "+base, 30)
	ourIDs := []string{m1.ID, m2.ID, m3.ID}

	search := base
	page, err := repo.FindPageAnyStatus(ctx, nil, repository.PageCap, &search)
	require.NoError(t, err)

	ours := filterCatalogByIDs(page, ourIDs)
	require.Equal(t, []string{m1.ID, m2.ID, m3.ID}, catalogIDs(ours),
		"FindPageAnyStatus must return rows in sort_order ASC order")
}

func TestMasterCardgroupRepository_FindPageAnyStatus_CardCountAggregation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	base := uuid.NewString()
	withCards := insertDraftMCG(t, ctx, "AdminCards WithCards "+base)
	insertMasterCards(t, ctx, withCards.ID, 4)
	empty := insertDraftMCG(t, ctx, "AdminCards Empty "+base)

	search := base
	page, err := repo.FindPageAnyStatus(ctx, nil, repository.PageCap, &search)
	require.NoError(t, err)

	ours := filterCatalogByIDs(page, []string{withCards.ID, empty.ID})
	counts := map[string]int64{}
	for _, it := range ours {
		counts[it.Cardgroup.ID] = it.CardCount
	}
	require.Equal(t, int64(4), counts[withCards.ID],
		"draft deck with 4 cards must report cardCount=4")
	require.Equal(t, int64(0), counts[empty.ID],
		"draft deck with no cards must report cardCount=0")
}

func TestMasterCardgroupRepository_FindPageAnyStatus_ForwardPagination(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	base := uuid.NewString()
	m1 := insertPublishedMCG(t, ctx, "AdminPag1 "+base, 1)
	m2 := insertDraftMCG(t, ctx, "AdminPag2 "+base)
	sortOrder2 := 2
	err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		_, err := repo.UpdateTx(ctx, tx, m2.ID, repository.MasterCardgroupUpdate{SortOrder: &sortOrder2})
		return err
	})
	require.NoError(t, err)
	m3 := insertPublishedMCG(t, ctx, "AdminPag3 "+base, 3)
	ourIDs := []string{m1.ID, m2.ID, m3.ID}

	search := base

	fwd1, err := repo.FindPageAnyStatus(ctx, nil, 2, &search)
	require.NoError(t, err)
	ours1 := filterCatalogByIDs(fwd1, ourIDs)
	require.Equal(t, []string{m1.ID, m2.ID}, catalogIDs(ours1),
		"forward first=2 yields [m1, m2]")
}

func TestMasterCardgroupRepository_FindByIDForUpdateTx_LocksRow(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)
	draft := insertDraftMCG(t, ctx, "Lock Lifecycle "+uuid.NewString())

	tx1 := testDB.GORM.WithContext(ctx).Begin()
	require.NoError(t, tx1.Error)
	defer tx1.Rollback()
	got, err := repo.FindByIDForUpdateTx(ctx, repository.NewTxForTest(tx1), draft.ID)
	require.NoError(t, err)
	require.Equal(t, draft.ID, got.ID)
	require.Equal(t, domain.MasterStatusDraft, got.Status)

	tx2 := testDB.GORM.WithContext(ctx).Begin()
	require.NoError(t, tx2.Error)
	defer tx2.Rollback()
	var id string
	err = tx2.Raw("SELECT id FROM master_cardgroups WHERE id = ? FOR UPDATE NOWAIT", draft.ID).Scan(&id).Error
	var pgErr *pgconn.PgError
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, "55P03", pgErr.Code)
}

func TestMasterCardgroupRepository_FindByIDForUpdateTx_NotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)

	tx := testDB.GORM.WithContext(ctx).Begin()
	require.NoError(t, tx.Error)
	defer tx.Rollback()
	got, err := repo.FindByIDForUpdateTx(ctx, repository.NewTxForTest(tx), uuid.NewString())
	require.ErrorIs(t, err, repository.ErrNotFound)
	require.Nil(t, got)
}

func TestMasterCardgroupRepository_SaveLifecycleTx_RefreshesUpdatedAt(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)
	draft := insertDraftMCG(t, ctx, "Save Lifecycle "+uuid.NewString())
	require.NoError(t, testDB.GORM.WithContext(ctx).Exec("SELECT pg_sleep(0.005)").Error)

	var saved *domain.MasterCardgroup
	require.NoError(t, testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		m, err := repo.FindByIDForUpdateTx(ctx, repository.NewTxForTest(tx), draft.ID)
		require.NoError(t, err)
		require.NoError(t, m.Publish(1))
		m.Name = domain.CardgroupName("Name outside lifecycle")
		saved, err = repo.SaveLifecycleTx(ctx, repository.NewTxForTest(tx), m)
		return err
	}))

	require.Equal(t, domain.MasterStatusPublished, saved.Status)
	require.Equal(t, draft.Version+1, saved.Version)
	require.Equal(t, draft.Name, saved.Name)
	require.True(t, saved.UpdatedAt.After(draft.UpdatedAt))

	persisted, err := repo.FindByID(ctx, draft.ID)
	require.NoError(t, err)
	require.Equal(t, saved, persisted)
}

func TestMasterCardgroupRepository_SaveLifecycleTx_NotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)
	m := newMasterCardgroupMinimal("Missing Lifecycle " + uuid.NewString())

	tx := testDB.GORM.WithContext(ctx).Begin()
	require.NoError(t, tx.Error)
	defer tx.Rollback()
	got, err := repo.SaveLifecycleTx(ctx, repository.NewTxForTest(tx), m)
	require.ErrorIs(t, err, repository.ErrNotFound)
	require.Nil(t, got)
}

func TestMasterCardgroupRepository_CountCardsTx_CountsOwnedCards(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)
	draft := insertDraftMCG(t, ctx, "Owned Cards "+uuid.NewString())
	other := insertDraftMCG(t, ctx, "Other Cards "+uuid.NewString())
	insertMasterCards(t, ctx, draft.ID, 2)
	insertMasterCards(t, ctx, other.ID, 1)

	tx := testDB.GORM.WithContext(ctx).Begin()
	require.NoError(t, tx.Error)
	defer tx.Rollback()
	count, err := repo.CountCardsTx(ctx, repository.NewTxForTest(tx), draft.ID)
	require.NoError(t, err)
	require.Equal(t, int64(2), count)

	require.NoError(t, tx.Exec("DELETE FROM master_cards WHERE master_cardgroup_id = ?", draft.ID).Error)
	count, err = repo.CountCardsTx(ctx, repository.NewTxForTest(tx), draft.ID)
	require.NoError(t, err)
	require.Zero(t, count)
}

func TestMasterCardgroupRepository_UpdateTx_EmptyPatch_ReadsOnTx(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)
	m := newMasterCardgroupMinimal("Empty patch " + uuid.NewString())
	var got *domain.MasterCardgroup
	err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		if err := repo.CreateTx(ctx, tx, m); err != nil {
			return err
		}
		var err error
		got, err = repo.UpdateTx(ctx, tx, m.ID, repository.MasterCardgroupUpdate{})
		return err
	})
	require.NoError(t, err)
	require.Equal(t, m.ID, got.ID)
	require.Equal(t, m.Name, got.Name)
}

func TestMasterCardgroupRepository_CreateTx_DuplicateNameIgnoringCase(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)
	suffix := uuid.NewString()
	deck := newMasterCardgroupMinimal("Deck " + suffix)
	createMasterCardgroupForTest(t, ctx, repo, deck)
	name := "DECK " + suffix
	err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		return repo.CreateTx(ctx, tx, newMasterCardgroupMinimal(name))
	})
	require.ErrorIs(t, err, repository.ErrMasterCardgroupDuplicateName)
}

func TestMasterCardgroupRepository_UpdateTx_RenameToExistingNameIgnoringCase(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)
	suffix := uuid.NewString()
	deck := newMasterCardgroupMinimal("Deck " + suffix)
	createMasterCardgroupForTest(t, ctx, repo, deck)
	name := "DECK " + suffix
	other := newMasterCardgroupMinimal("Other " + suffix)
	createMasterCardgroupForTest(t, ctx, repo, other)
	err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		_, err := repo.UpdateTx(ctx, tx, other.ID, repository.MasterCardgroupUpdate{Name: &name})
		return err
	})
	require.ErrorIs(t, err, repository.ErrMasterCardgroupDuplicateName)
}

func TestMasterCardgroupRepository_UpdateTx_OwnNameCaseChange_Succeeds(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)
	suffix := uuid.NewString()
	deck := newMasterCardgroupMinimal("Deck " + suffix)
	createMasterCardgroupForTest(t, ctx, repo, deck)
	name := "DECK " + suffix
	err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		_, err := repo.UpdateTx(ctx, tx, deck.ID, repository.MasterCardgroupUpdate{Name: &name})
		return err
	})
	require.NoError(t, err)
	stored, err := repo.FindByID(ctx, deck.ID)
	require.NoError(t, err)
	require.Equal(t, name, stored.Name.String())
}
