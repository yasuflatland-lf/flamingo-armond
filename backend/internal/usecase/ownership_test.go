package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
)

type mockOwnershipFinder struct {
	result *domain.Cardgroup
	err    error
}

func (m *mockOwnershipFinder) FindByID(_ context.Context, _ domain.CardgroupID) (*domain.Cardgroup, error) {
	return m.result, m.err
}

func TestFindOwnedCardgroup_MissingAndForeignReturnTheSameError(t *testing.T) {
	t.Parallel()

	notFound := errors.New("hidden")
	owner := &domain.Cardgroup{ID: "cg", OwnerID: "caller"}
	infra := errors.New("db down")
	for _, tc := range []struct {
		name string
		repo mockOwnershipFinder
		want error
	}{
		{"owner", mockOwnershipFinder{result: owner}, nil},
		{"missing", mockOwnershipFinder{err: repository.ErrNotFound}, notFound},
		{"foreign", mockOwnershipFinder{result: &domain.Cardgroup{ID: "cg", OwnerID: "other"}}, notFound},
		{"database failure", mockOwnershipFinder{err: infra}, infra},
		{"canceled", mockOwnershipFinder{err: context.Canceled}, context.Canceled},
		{"deadline exceeded", mockOwnershipFinder{err: context.DeadlineExceeded}, context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := findOwnedCardgroup(t.Context(), &tc.repo, "cg", "caller", notFound)
			if tc.want == nil {
				require.NoError(t, err)
				require.Same(t, owner, got)
				return
			}
			require.Nil(t, got)
			if tc.want == infra {
				require.ErrorIs(t, err, infra)
				require.EqualError(t, err, "usecase: authorize cardgroup: find by id: db down")
				return
			}
			require.True(t, err == tc.want, "expected identical error, got %v", err)
		})
	}
}
