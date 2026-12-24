package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase"
)

type stubPublishAdminChecker struct{}

func (stubPublishAdminChecker) IsAdmin(_ context.Context, _ domain.UserID) (bool, error) {
	return true, nil
}

func newPublishTestUsecase(repo repository.MasterCardgroupRepository) usecase.MasterCatalogAdminUsecase {
	db := testDB.GORM
	return usecase.NewMasterCatalogAdminUsecase(repository.NewTxRunner(db), repo, usecase.NewAdminGate(stubPublishAdminChecker{}, repository.NewUserRoleRepository(db)))
}

func publishAdminContext(t *testing.T) context.Context {
	t.Helper()
	ctx := context.Background()
	id := insertAuthUser(t, ctx)
	seedUserRole(t, ctx, id, roleIDByName(t, ctx, string(domain.AdminRoleName)))
	return authenticatedContext(ctx, id)
}

func TestPublishMaster_Integration_ConcurrentBumpsVersionExactlyOnce(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(publishAdminContext(t), 10*time.Second)
	defer cancel()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)
	uc := newPublishTestUsecase(repo)
	draft := insertDraftMCG(t, ctx, "Concurrent Publish "+uuid.NewString())
	insertMasterCards(t, ctx, string(draft.ID), 1)

	type result struct {
		out usecase.PublishMasterOutcome
		err error
	}
	start := make(chan struct{})
	results := make(chan result, 2)
	for range cap(results) {
		go func() {
			<-start
			out, err := uc.PublishMaster(ctx, string(draft.ID))
			results <- result{out: out, err: err}
		}()
	}
	close(start)
	for range cap(results) {
		got := <-results
		require.NoError(t, got.err)
		require.False(t, got.out.EmptyMaster)
		require.NotNil(t, got.out.Master)
		require.Equal(t, domain.MasterStatusPublished, got.out.Master.Status)
		require.Equal(t, draft.Version+1, got.out.Master.Version)
		require.Equal(t, int64(1), got.out.CardCount)
	}

	persisted, err := repo.FindByID(ctx, draft.ID)
	require.NoError(t, err)
	require.Equal(t, domain.MasterStatusPublished, persisted.Status)
	require.Equal(t, draft.Version+1, persisted.Version)
}

func TestPublishMaster_Integration_UnpublishKeepsVersion(t *testing.T) {
	t.Parallel()
	ctx := publishAdminContext(t)
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)
	uc := newPublishTestUsecase(repo)
	draft := insertDraftMCG(t, ctx, "Unpublish Lifecycle "+uuid.NewString())
	insertMasterCards(t, ctx, string(draft.ID), 2)

	published, err := uc.PublishMaster(ctx, string(draft.ID))
	require.NoError(t, err)
	require.NotNil(t, published.Master)
	require.Equal(t, draft.Version+1, published.Master.Version)

	unpublished, err := uc.UnpublishMaster(ctx, string(draft.ID))
	require.NoError(t, err)
	require.NotNil(t, unpublished)
	require.Equal(t, domain.MasterStatusDraft, unpublished.Master.Status)
	require.Equal(t, published.Master.Version, unpublished.Master.Version)
	require.Equal(t, int64(2), unpublished.CardCount)

	persisted, err := repo.FindByID(ctx, draft.ID)
	require.NoError(t, err)
	require.Equal(t, unpublished.Master, persisted)
}
