package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"backend/internal/domain"
)

func TestAdmitNewCardgroupTx_OrderLockAdminCount(t *testing.T) {
	t.Parallel()
	tx := &gorm.DB{}
	repo := &mockCardgroupRepository{countResult: 6}
	roles := &mockAdminRoleTxReader{onCall: func() {
		repo.events = append(repo.events, "admin")
	}}

	q, err := admitNewCardgroupTx(context.Background(), tx, repo, roles, "owner")

	require.NoError(t, err)
	require.Equal(t, []string{"lock", "admin", "count"}, repo.events)
	require.Same(t, tx, repo.lockTx)
	require.Same(t, tx, roles.gotTx)
	require.Same(t, tx, repo.countTx)
	require.Equal(t, "owner", roles.gotUser)
	require.Equal(t, domain.AdminRoleName, roles.gotRole)
	require.Equal(t, &CardgroupLimitInfo{Limit: 5, Current: 6}, cardgroupLimitInfo(q))
}

func TestAdmitNewCardgroupTx_AdminExempt(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{countResult: 6}
	roles := &mockAdminRoleTxReader{isAdmin: true}

	q, err := admitNewCardgroupTx(context.Background(), &gorm.DB{}, repo, roles, "owner")

	require.NoError(t, err)
	require.Equal(t, 6, q.Current())
	require.Nil(t, cardgroupLimitInfo(q))
	require.Equal(t, []string{"lock", "count"}, repo.events)
}

var admissionErrorSteps = []struct {
	label  string
	events []string
	inject func(*mockCardgroupRepository, *mockAdminRoleTxReader, error)
}{
	{"acquire owner cardgroup lock", []string{"lock"}, func(repo *mockCardgroupRepository, _ *mockAdminRoleTxReader, err error) { repo.lockErr = err }},
	{"read admin role", []string{"lock", "admin"}, func(_ *mockCardgroupRepository, roles *mockAdminRoleTxReader, err error) { roles.err = err }},
	{"count owner cardgroups", []string{"lock", "admin", "count"}, func(repo *mockCardgroupRepository, _ *mockAdminRoleTxReader, err error) { repo.countErr = err }},
}

func TestAdmitNewCardgroupTx_ErrorsWrappedWithLabel(t *testing.T) {
	t.Parallel()
	cause := errors.New("database unavailable")
	for _, step := range admissionErrorSteps {
		t.Run(step.label, func(t *testing.T) {
			t.Parallel()
			repo := &mockCardgroupRepository{}
			roles := &mockAdminRoleTxReader{onCall: func() {
				repo.events = append(repo.events, "admin")
			}}
			step.inject(repo, roles, cause)

			_, err := admitNewCardgroupTx(context.Background(), &gorm.DB{}, repo, roles, "owner")

			require.ErrorIs(t, err, cause)
			assertInternalChain(t, err, step.label)
			require.Equal(t, step.events, repo.events)
		})
	}
}

func TestAdmitNewCardgroupTx_ContextErrorPassesThroughUnwrapped(t *testing.T) {
	t.Parallel()
	for _, step := range admissionErrorSteps {
		for _, cause := range []error{context.Canceled, context.DeadlineExceeded} {
			t.Run(step.label+"/"+cause.Error(), func(t *testing.T) {
				t.Parallel()
				repo := &mockCardgroupRepository{}
				roles := &mockAdminRoleTxReader{}
				step.inject(repo, roles, cause)

				_, err := admitNewCardgroupTx(context.Background(), &gorm.DB{}, repo, roles, "owner")

				require.ErrorIs(t, err, cause)
				if err != cause {
					t.Fatalf("expected unwrapped %v, got %v (%T)", cause, err, err)
				}
			})
		}
	}
}
