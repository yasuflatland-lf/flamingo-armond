package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"

	"backend/internal/domain"
	"backend/internal/repository"
)

type recordingUserFinder struct {
	user  *domain.User
	err   error
	gotID string
	calls int
}

func (f *recordingUserFinder) FindByID(_ context.Context, id domain.UserID) (*domain.User, error) {
	f.calls++
	f.gotID = string(id)
	return f.user, f.err
}

func TestSetUserPreference_ErrorPaths(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		upsertErr error
		findErr   error
	}{
		{name: "write failure", upsertErr: errors.New("db down")},
		{name: "write cancellation", upsertErr: context.Canceled},
		{name: "refetch missing user", findErr: repository.ErrNotFound},
		{name: "refetch deadline", findErr: context.DeadlineExceeded},
		{name: "refetch failure", findErr: errors.New("db down")},
		{name: "success"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			finder := &recordingUserFinder{err: tc.findErr}
			if tc.findErr == nil {
				finder.user = &domain.User{ID: "u1"}
			}
			var upsertID string
			upsert := func(_ context.Context, id domain.UserID) error {
				upsertID = string(id)
				return tc.upsertErr
			}

			got, err := setUserPreference(authedCtx("u1"), upsert, finder, "op")
			if tc.upsertErr != nil && finder.calls != 0 {
				t.Fatalf("FindByID calls = %d, want 0 after write failure", finder.calls)
			}
			switch {
			case tc.upsertErr == context.Canceled:
				if err != context.Canceled {
					t.Fatalf("got %v, want unwrapped context.Canceled", err)
				}
			case tc.upsertErr != nil:
				assertInternalChain(t, err, "op")
			case tc.findErr == repository.ErrNotFound:
				if !errors.Is(err, repository.ErrNotFound) || !strings.Contains(err.Error(), "op: refetch own user row: user disappeared") {
					t.Fatalf("unexpected missing user error: %v", err)
				}
			case tc.findErr == context.DeadlineExceeded:
				if err != context.DeadlineExceeded {
					t.Fatalf("got %v, want unwrapped context.DeadlineExceeded", err)
				}
			case tc.findErr != nil:
				assertInternalChain(t, err, "op: refetch own user row")
			default:
				if err != nil {
					t.Fatalf("setUserPreference: %v", err)
				}
				if upsertID != "u1" || finder.gotID != "u1" {
					t.Fatalf("upsert ID = %q, FindByID ID = %q, want u1 for both", upsertID, finder.gotID)
				}
				if got != finder.user {
					t.Fatalf("got user %p, want %p", got, finder.user)
				}
			}
		})
	}
}
