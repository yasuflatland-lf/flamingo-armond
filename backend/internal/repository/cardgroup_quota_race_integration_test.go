package repository_test

// Concurrency integration tests for the per-owner cardgroup quota. They run
// against the testcontainer Postgres; TestMain, testDB, insertAuthUser,
// seedMasterDeck and countCardgroupsForOwner are defined in sibling files and
// shared across this package.

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase"
)

// seedOwnerWithCardgroups returns a new owner's ID and authenticated context.
func seedOwnerWithCardgroups(t *testing.T, count int) (string, context.Context) {
	t.Helper()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	now := time.Now().UTC()
	for i := range count {
		cg, err := domain.NewCardgroup(domain.UserID(ownerID), domain.CardgroupName(fmt.Sprintf("Existing %d", i)), now)
		require.NoError(t, err)
		seedCardgroup(t, ctx, cg)
	}
	return ownerID, auth.ContextWithUser(ctx, &auth.AuthUser{Sub: ownerID})
}

func TestCardgroupCreate_Integration_ConcurrentCreatesRespectQuota(t *testing.T) {
	t.Parallel()
	ownerID, authedCtx := seedOwnerWithCardgroups(t, domain.GeneralUserCardgroupLimit-1)
	ctx, cancel := context.WithTimeout(authedCtx, 15*time.Second)
	defer cancel()
	cgRepo := repository.NewCardgroupRepository(testDB.GORM)
	uc := usecase.NewCardgroupUsecase(testDB.GORM, cgRepo, repository.NewUserRoleRepository(testDB.GORM))

	const workers = 8
	outcomes := make([]usecase.CreateCardgroupOutcome, workers)
	errs := make([]error, workers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			<-start
			outcomes[i], errs[i] = uc.Create(ctx, usecase.CreateCardgroupInput{Name: fmt.Sprintf("Race %d", i)})
		}(i)
	}
	close(start)
	wg.Wait()

	created, limited := 0, 0
	for i := 0; i < workers; i++ {
		require.NoError(t, errs[i])
		if outcomes[i].Cardgroup != nil {
			created++
		}
		if outcomes[i].LimitReached != nil {
			limited++
		}
	}
	require.Equal(t, 1, created, "exactly one concurrent create fits under the quota")
	require.Equal(t, workers-1, limited)
	require.Equal(t, domain.GeneralUserCardgroupLimit, countCardgroupsForOwner(t, ctx, ownerID))
}

func TestCardgroupCreate_Integration_DemotionWhileWaitingOnOwnerLockEnforcesQuota(t *testing.T) {
	// Not parallel: the holder and the blocked create hold two connections of the shared test pool
	// while the poll and the demotion each need a third, so a parallel peer doing the same deadlocks the pool.
	const limit = domain.GeneralUserCardgroupLimit
	ownerID, authedCtx := seedOwnerWithCardgroups(t, limit)
	ctx, cancel := context.WithTimeout(authedCtx, 15*time.Second)
	defer cancel()
	db := testDB.GORM.WithContext(ctx)
	cgRepo := repository.NewCardgroupRepository(testDB.GORM)
	roles := repository.NewUserRoleRepository(testDB.GORM)
	uc := usecase.NewCardgroupUsecase(testDB.GORM, cgRepo, roles)

	adminID := roleIDByName(t, ctx, string(domain.AdminRoleName))
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		return roles.SetUserRolesTx(ctx, tx, ownerID, []string{adminID})
	}))

	holder := db.Begin()
	require.NoError(t, holder.Error)
	defer holder.Rollback()
	require.NoError(t, cgRepo.AcquireUserCardgroupLockTx(ctx, holder, ownerID))
	var holderPID int
	require.NoError(t, holder.Raw("SELECT pg_backend_pid()").Scan(&holderPID).Error)

	type createResult struct {
		outcome usecase.CreateCardgroupOutcome
		err     error
	}
	results := make(chan createResult, 1)
	go func() {
		outcome, err := uc.Create(ctx, usecase.CreateCardgroupInput{Name: "After demotion"})
		results <- createResult{outcome: outcome, err: err}
	}()

	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		// Match this holder so advisory waits from parallel tests cannot
		// trigger the demotion before Create reaches the owner lock.
		var waiting bool
		require.NoError(t, db.Raw(`
			SELECT EXISTS (
				SELECT 1 FROM pg_locks
				WHERE locktype = 'advisory' AND NOT granted
					AND ? = ANY(pg_blocking_pids(pid))
			)`, holderPID).Scan(&waiting).Error)
		if waiting {
			break
		}
		select {
		case result := <-results:
			t.Fatalf("create completed before acquiring the owner lock: %+v, error: %v", result.outcome, result.err)
		case <-ctx.Done():
			t.Fatalf("waiting for create to block on the owner lock: %v", ctx.Err())
		case <-ticker.C:
		}
	}

	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		return roles.SetUserRolesTx(ctx, tx, ownerID, nil)
	}))
	require.NoError(t, holder.Rollback().Error)

	select {
	case result := <-results:
		require.NoError(t, result.err)
		require.Nil(t, result.outcome.Cardgroup)
		require.Equal(t, &usecase.CardgroupLimitInfo{Limit: limit, Current: limit}, result.outcome.LimitReached)
	case <-ctx.Done():
		t.Fatalf("waiting for create after releasing the owner lock: %v", ctx.Err())
	}
	require.Equal(t, limit, countCardgroupsForOwner(t, ctx, ownerID))
}

func TestCardgroupQuota_Integration_ConcurrentCreateAndImportRespectQuota(t *testing.T) {
	t.Parallel()
	ownerID, authedCtx := seedOwnerWithCardgroups(t, domain.GeneralUserCardgroupLimit-1)
	ctx, cancel := context.WithTimeout(authedCtx, 15*time.Second)
	defer cancel()
	cgRepo := repository.NewCardgroupRepository(testDB.GORM)
	cgUC := usecase.NewCardgroupUsecase(testDB.GORM, cgRepo, repository.NewUserRoleRepository(testDB.GORM))
	catalogUC := newMasterCatalogUsecaseForParityTest(t)
	masterID := seedMasterDeck(t, context.Background(), "Quota Race Master "+uuid.NewString(), []*domain.MasterCard{
		masterCardFixture("front", "back", 0),
	})

	const perKind = 4
	succeeded := make([]bool, 2*perKind)
	errs := make([]error, 2*perKind)
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2 * perKind)
	for i := 0; i < perKind; i++ {
		go func(i int) {
			defer wg.Done()
			<-start
			out, err := cgUC.Create(ctx, usecase.CreateCardgroupInput{Name: fmt.Sprintf("Race %d", i)})
			succeeded[i], errs[i] = out.Cardgroup != nil, err
		}(i)
		go func(i int) {
			defer wg.Done()
			<-start
			out, err := catalogUC.ImportMaster(ctx, masterID)
			succeeded[perKind+i], errs[perKind+i] = out.Cardgroup != nil, err
		}(i)
	}
	close(start)
	wg.Wait()

	total := 0
	for i := range errs {
		require.NoError(t, errs[i])
		if succeeded[i] {
			total++
		}
	}
	require.Equal(t, 1, total, "exactly one concurrent create or import fits under the quota")
	require.Equal(t, domain.GeneralUserCardgroupLimit, countCardgroupsForOwner(t, ctx, ownerID))
}

func TestCardgroupQuota_Integration_ConcurrentImportsRespectQuota(t *testing.T) {
	t.Parallel()
	ownerID, authedCtx := seedOwnerWithCardgroups(t, domain.GeneralUserCardgroupLimit-1)
	ctx, cancel := context.WithTimeout(authedCtx, 15*time.Second)
	defer cancel()
	catalogUC := newMasterCatalogUsecaseForParityTest(t)
	masterID := seedMasterDeck(t, ctx, "Quota Import Race Master "+uuid.NewString(), []*domain.MasterCard{
		masterCardFixture("front", "back", 0),
	})

	const workers = 8
	outcomes := make([]usecase.ImportMasterOutcome, workers)
	errs := make([]error, workers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			<-start
			outcomes[i], errs[i] = catalogUC.ImportMaster(ctx, masterID)
		}(i)
	}
	close(start)
	wg.Wait()

	imported, limited := 0, 0
	for i := 0; i < workers; i++ {
		require.NoError(t, errs[i])
		if outcomes[i].Cardgroup != nil {
			imported++
		}
		if outcomes[i].LimitReached != nil {
			limited++
		}
	}
	require.Equal(t, 1, imported, "exactly one concurrent import fits under the quota")
	require.Equal(t, workers-1, limited)
	require.Equal(t, domain.GeneralUserCardgroupLimit, countCardgroupsForOwner(t, ctx, ownerID))
}
func TestCardgroupQuota_Integration_ImportDuringDemotion_RespectsQuota(t *testing.T) {
	// Not parallel: the holder and the blocked import hold two connections of the shared test pool
	// while the poll and the demotion each need a third, so a parallel peer doing the same deadlocks the pool.
	const limit = domain.GeneralUserCardgroupLimit
	ownerID, authedCtx := seedOwnerWithCardgroups(t, limit)
	ctx, cancel := context.WithTimeout(authedCtx, 15*time.Second)
	defer cancel()
	db := testDB.GORM.WithContext(ctx)
	cgRepo := repository.NewCardgroupRepository(testDB.GORM)
	roles := repository.NewUserRoleRepository(testDB.GORM)
	uc := newMasterCatalogUsecaseForParityTest(t)
	masterID := seedMasterDeck(t, ctx, "Demotion Race Master "+uuid.NewString(), []*domain.MasterCard{
		masterCardFixture("front", "back", 0),
	})

	adminID := roleIDByName(t, ctx, string(domain.AdminRoleName))
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		return roles.SetUserRolesTx(ctx, tx, ownerID, []string{adminID})
	}))

	holder := db.Begin()
	require.NoError(t, holder.Error)
	defer holder.Rollback()
	require.NoError(t, cgRepo.AcquireUserCardgroupLockTx(ctx, holder, ownerID))
	var holderPID int
	require.NoError(t, holder.Raw("SELECT pg_backend_pid()").Scan(&holderPID).Error)

	type importResult struct {
		outcome usecase.ImportMasterOutcome
		err     error
	}
	results := make(chan importResult, 1)
	go func() {
		outcome, err := uc.ImportMaster(ctx, masterID)
		results <- importResult{outcome: outcome, err: err}
	}()

	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		// Match this holder so advisory waits from parallel tests cannot
		// trigger the demotion before ImportMaster reaches the owner lock.
		var waiting bool
		require.NoError(t, db.Raw(`
			SELECT EXISTS (
				SELECT 1 FROM pg_locks
				WHERE locktype = 'advisory' AND NOT granted
					AND ? = ANY(pg_blocking_pids(pid))
			)`, holderPID).Scan(&waiting).Error)
		if waiting {
			break
		}
		select {
		case result := <-results:
			t.Fatalf("import completed before acquiring the owner lock: %+v, error: %v", result.outcome, result.err)
		case <-ctx.Done():
			t.Fatalf("waiting for import to block on the owner lock: %v", ctx.Err())
		case <-ticker.C:
		}
	}

	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		return roles.SetUserRolesTx(ctx, tx, ownerID, nil)
	}))
	require.NoError(t, holder.Rollback().Error)

	select {
	case result := <-results:
		require.NoError(t, result.err)
		require.Nil(t, result.outcome.Cardgroup)
		require.False(t, result.outcome.NotFound)
		require.Equal(t, &usecase.CardgroupLimitInfo{Limit: limit, Current: limit}, result.outcome.LimitReached)
	case <-ctx.Done():
		t.Fatalf("waiting for import after releasing the owner lock: %v", ctx.Err())
	}
	require.Equal(t, limit, countCardgroupsForOwner(t, ctx, ownerID))
}
