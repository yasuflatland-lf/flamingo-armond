package loader

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/graph-gophers/dataloader/v7"

	"backend/internal/domain"
	"backend/internal/repository"
)

type waitUserRepo struct{ repository.UserRepository }

func (waitUserRepo) LastSignInByUserIDs(context.Context, []string) (map[string]*time.Time, error) {
	return nil, nil
}

type waitUserRoleRepo struct{ repository.UserRoleRepository }

func (waitUserRoleRepo) ListByUserIDs(context.Context, []string) (map[string][]*domain.Role, error) {
	return nil, nil
}

type waitCardgroupRepo struct{ repository.CardgroupRepository }

func (waitCardgroupRepo) FindByIDs(_ context.Context, ids []string) (map[string]*domain.Cardgroup, error) {
	return map[string]*domain.Cardgroup{ids[0]: {ID: domain.CardgroupID(ids[0])}}, nil
}

type waitCardRepo struct{ repository.CardReadRepository }

func (waitCardRepo) FindByIDs(_ context.Context, ids []string) (map[string]*domain.Card, error) {
	return map[string]*domain.Card{ids[0]: {ID: domain.CardID(ids[0])}}, nil
}

type waitUserCardFSRSRepo struct{}

func (waitUserCardFSRSRepo) FindByUserAndCardIDs(context.Context, string, []string) (map[string]*domain.UserCardFSRS, error) {
	return nil, nil
}

type waitUserPreferenceRepo struct {
	repository.UserPreferenceRepository
}

func (waitUserPreferenceRepo) FindByUserIDs(context.Context, []string) ([]*domain.UserPreference, error) {
	return nil, nil
}

func assertBatchWait[V any](t *testing.T, name string, l *dataloader.Loader[string, V]) {
	t.Helper()
	start := time.Now()
	if _, err := l.Load(context.Background(), "key")(); err != nil {
		t.Errorf("%s: unexpected load error: %v", name, err)
	}
	if elapsed := time.Since(start); elapsed != batchWait {
		t.Errorf("%s: elapsed = %v, want %v", name, elapsed, batchWait)
	}
}

func TestLoaders_ResolveWithinBatchWait(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		loaders := NewWithUserCardFSRS(
			waitUserRepo{}, waitUserRoleRepo{}, waitCardgroupRepo{}, waitCardRepo{},
			waitUserPreferenceRepo{}, waitUserCardFSRSRepo{}, "viewer",
		)

		assertBatchWait(t, "RoleByUserID", loaders.RoleByUserID)
		assertBatchWait(t, "LastSignInByUserID", loaders.LastSignInByUserID)
		assertBatchWait(t, "Cardgroup", loaders.Cardgroup)
		assertBatchWait(t, "Card", loaders.Card)
		assertBatchWait(t, "UserCardFSRS", loaders.UserCardFSRS)
		assertBatchWait(t, "UserPreference", loaders.UserPreference)
	})
}
