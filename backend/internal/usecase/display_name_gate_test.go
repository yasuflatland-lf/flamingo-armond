package usecase

import (
	"context"
	"testing"

	"github.com/rotisserie/eris"
	"github.com/stretchr/testify/require"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

type displayNameFinder func(context.Context, domain.UserID) (*domain.User, error)

func (f displayNameFinder) FindByID(ctx context.Context, id domain.UserID) (*domain.User, error) {
	return f(ctx, id)
}

func TestDisplayNameGate_Require(t *testing.T) {
	require.Panics(t, func() { NewDisplayNameGate(nil) })
	caller := &auth.AuthUser{Sub: "caller"}
	name := domain.DisplayName("Alice")
	failure := eris.New("offline")
	for _, tc := range []struct {
		name      string
		caller    *auth.AuthUser
		user      *domain.User
		err, want error
	}{
		{"anonymous", nil, nil, nil, nil},
		{"empty subject", &auth.AuthUser{}, nil, nil, nil},
		{"named", caller, &domain.User{DisplayName: &name}, nil, nil},
		{"unnamed", caller, &domain.User{}, nil, ucerr.ErrDisplayNameMissing},
		{"missing row", caller, nil, eris.Wrap(repository.ErrNotFound, "find"), ucerr.ErrDisplayNameMissing},
		{"cancelled", caller, nil, context.Canceled, context.Canceled},
		{"deadline", caller, nil, context.DeadlineExceeded, context.DeadlineExceeded},
		{"repository failure", caller, nil, failure, failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			if tc.caller != nil {
				ctx = auth.ContextWithUser(ctx, tc.caller)
			}
			calls := 0
			gate := NewDisplayNameGate(displayNameFinder(func(_ context.Context, id domain.UserID) (*domain.User, error) {
				calls++
				require.Equal(t, caller.Sub, string(id))
				return tc.user, tc.err
			}))
			err := gate.Require(ctx)
			if tc.caller == nil || tc.caller.Sub == "" {
				require.Zero(t, calls)
			} else {
				require.Equal(t, 1, calls)
			}
			if tc.err == failure {
				require.ErrorIs(t, err, failure)
				require.EqualError(t, err, "usecase: display name gate: find user: offline")
			} else {
				require.Equal(t, tc.want, err)
			}
		})
	}
}
