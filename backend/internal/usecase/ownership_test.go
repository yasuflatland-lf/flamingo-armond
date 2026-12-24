package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
)

const (
	testCardID      = "aaaaaaaa-1234-4abc-8def-0123456789ab"
	testCardgroupID = "bbbbbbbb-1234-4abc-8def-0123456789ab"
)

type mockOwnershipFinder struct {
	ids    []domain.CardgroupID
	result *domain.Cardgroup
	err    error
}

func (m *mockOwnershipFinder) FindByID(_ context.Context, id domain.CardgroupID) (*domain.Cardgroup, error) {
	m.ids = append(m.ids, id)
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

func forEachMalformedID(t *testing.T, check func(*testing.T, string)) {
	t.Helper()
	for _, id := range []string{
		"{" + testCardgroupID + "}",
		strings.ReplaceAll(testCardgroupID, "-", ""),
		"urn:uuid:" + testCardgroupID,
		"not-a-uuid",
	} {
		t.Run(id, func(t *testing.T) { check(t, id) })
	}
}

func TestAuthorizeCardgroupInput_UpperCaseID_ReturnsLowerCaseID(t *testing.T) {
	t.Parallel()
	repo := &mockOwnershipFinder{result: &domain.Cardgroup{ID: testCardgroupID, OwnerID: "caller"}}
	id, err := authorizeCardgroupInput(t.Context(), repo, strings.ToUpper(testCardgroupID), "caller")
	require.NoError(t, err)
	require.Equal(t, domain.CardgroupID(testCardgroupID), id)
	require.Equal(t, []domain.CardgroupID{testCardgroupID}, repo.ids)
}

func TestAuthorizeCardgroupInput_MalformedID_ReturnsCardgroupNotFound(t *testing.T) {
	t.Parallel()
	forEachMalformedID(t, func(t *testing.T, id string) {
		repo := &mockOwnershipFinder{}
		got, err := authorizeCardgroupInput(t.Context(), repo, id, "caller")
		require.Empty(t, got)
		assertValidationError(t, err, "cardgroupId", "cardgroup not found")
		require.Empty(t, repo.ids)
	})
}
