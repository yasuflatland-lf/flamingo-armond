package usecase

import (
	"context"
	"testing"

	"github.com/rotisserie/eris"
	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
)

type mockPrefRepo struct {
	err            error
	called         int
	gotUserID      string
	gotCardgroupID string
}

func (m *mockPrefRepo) UpsertLastViewedCardgroup(_ context.Context, userID domain.UserID, cardgroupID domain.CardgroupID) error {
	m.called++
	m.gotUserID = string(userID)
	m.gotCardgroupID = string(cardgroupID)
	return m.err
}

type mockUserRefetchRepo struct {
	user  *domain.User
	err   error
	calls int
}

func (m *mockUserRefetchRepo) FindByID(_ context.Context, _ domain.UserID) (*domain.User, error) {
	m.calls++
	if m.err != nil {
		return nil, m.err
	}
	return m.user, nil
}

func TestLastViewedCardgroup_Anonymous_Unauthenticated(t *testing.T) {
	t.Parallel()

	prefs := &mockPrefRepo{}
	users := &mockUserRefetchRepo{}
	uc := NewLastViewedCardgroup(prefs, users)

	_, err := uc.Set(anonCtx(), testCardgroupID)
	assertUnauthenticated(t, err)
	if prefs.called != 0 {
		t.Fatalf("repository must not be called when caller is anonymous; got %d calls", prefs.called)
	}
}

func TestLastViewedCardgroup_HappyPath_ReturnsRefreshedUser(t *testing.T) {
	t.Parallel()

	cgID := testCardgroupID
	want := &domain.User{
		ID:          "u-1",
		DisplayName: dnPtr("Alice"),
	}
	prefs := &mockPrefRepo{}
	users := &mockUserRefetchRepo{user: want}
	uc := NewLastViewedCardgroup(prefs, users)

	outcome, err := uc.Set(authedCtx("u-1"), cgID)
	if err != nil {
		t.Fatalf("Set: unexpected error: %v", err)
	}
	if outcome.User == nil || outcome.User.ID != "u-1" {
		t.Fatalf("Set: outcome.User mismatch: got %+v, want %+v", outcome.User, want)
	}
	if outcome.Validation != nil {
		t.Fatalf("Set: unexpected Validation variant on success: %+v", outcome.Validation)
	}
	if prefs.called != 1 {
		t.Fatalf("expected 1 UpsertLastViewedCardgroup call, got %d", prefs.called)
	}
	if prefs.gotUserID != "u-1" {
		t.Fatalf("UpsertLastViewedCardgroup called with userID %q, want %q", prefs.gotUserID, "u-1")
	}
	if prefs.gotCardgroupID != cgID {
		t.Fatalf("UpsertLastViewedCardgroup called with cardgroupID %q, want %q", prefs.gotCardgroupID, cgID)
	}
	if users.calls != 1 {
		t.Fatalf("expected 1 FindByID call after upsert, got %d", users.calls)
	}
}

// Distinguishing unowned cardgroups from missing ones would leak their existence.
func TestLastViewedCardgroup_CardgroupNotFound_ValidationVariant(t *testing.T) {
	t.Parallel()

	prefs := &mockPrefRepo{err: repository.ErrCardgroupNotFound}
	users := &mockUserRefetchRepo{}
	uc := NewLastViewedCardgroup(prefs, users)

	outcome, err := uc.Set(authedCtx("u-1"), testCardgroupID)
	if err != nil {
		t.Fatalf("expected nil error (validation goes to outcome), got: %v", err)
	}
	if outcome.User != nil {
		t.Fatal("expected nil User on validation failure")
	}
	if outcome.Validation == nil {
		t.Fatal("expected non-nil Validation on cardgroup not found")
	}
	if outcome.Validation.Field != "cardgroupId" {
		t.Fatalf("expected Validation.Field=%q, got %q", "cardgroupId", outcome.Validation.Field)
	}
	if users.calls != 0 {
		t.Fatalf("FindByID must not be called after a sentinel error; got %d calls", users.calls)
	}
}

func TestLastViewedCardgroup_LegacyErrNotFound_FallsThroughToInternal(t *testing.T) {
	t.Parallel()

	prefs := &mockPrefRepo{err: repository.ErrNotFound}
	users := &mockUserRefetchRepo{}
	uc := NewLastViewedCardgroup(prefs, users)

	_, err := uc.Set(authedCtx("u-1"), testCardgroupID)
	assertInternalChain(t, err, "usecase: set last viewed cardgroup")
}

func TestLastViewedCardgroup_GenericRepoError_Internal(t *testing.T) {
	t.Parallel()

	prefs := &mockPrefRepo{err: eris.New("boom")}
	users := &mockUserRefetchRepo{}
	uc := NewLastViewedCardgroup(prefs, users)

	_, err := uc.Set(authedCtx("u-1"), testCardgroupID)
	assertInternalChain(t, err, "usecase: set last viewed cardgroup")
}

func TestLastViewedCardgroup_ContextCancelled_Cancelled(t *testing.T) {
	t.Parallel()

	prefs := &mockPrefRepo{err: context.Canceled}
	users := &mockUserRefetchRepo{}
	uc := NewLastViewedCardgroup(prefs, users)

	_, err := uc.Set(authedCtx("u-1"), testCardgroupID)
	assertCancelled(t, err)
	if err != context.Canceled {
		t.Fatalf("expected unwrapped context.Canceled, got %T: %v", err, err)
	}
}

func TestLastViewedCardgroup_RefetchUserMissing_Internal(t *testing.T) {
	t.Parallel()

	prefs := &mockPrefRepo{}
	users := &mockUserRefetchRepo{err: repository.ErrNotFound}
	uc := NewLastViewedCardgroup(prefs, users)

	_, err := uc.Set(authedCtx("u-1"), testCardgroupID)
	assertInternalChain(t, err, "usecase: last viewed cardgroup: refetch own user row")
	if prefs.called != 1 {
		t.Fatalf("UpsertLastViewedCardgroup must have been called once before the refetch failure; got %d", prefs.called)
	}
}

func TestLastViewedCardgroup_RefetchContextCancelled_Cancelled(t *testing.T) {
	t.Parallel()

	prefs := &mockPrefRepo{}
	users := &mockUserRefetchRepo{err: context.DeadlineExceeded}
	uc := NewLastViewedCardgroup(prefs, users)

	_, err := uc.Set(authedCtx("u-1"), testCardgroupID)
	assertCancelled(t, err)
}

func TestLastViewedCardgroup_EmptySub_Unauthenticated(t *testing.T) {
	t.Parallel()

	prefs := &mockPrefRepo{}
	users := &mockUserRefetchRepo{}
	uc := NewLastViewedCardgroup(prefs, users)

	_, err := uc.Set(authedCtx(""), testCardgroupID)
	assertUnauthenticated(t, err)
	if prefs.called != 0 {
		t.Fatalf("repository must not be called for empty sub; got %d calls", prefs.called)
	}
}

func TestLastViewedCardgroup_Set_MalformedID_NotFoundOrNotOwned(t *testing.T) {
	t.Parallel()
	forEachMalformedID(t, func(t *testing.T, id string) {
		prefs, users := &mockPrefRepo{}, &mockUserRefetchRepo{}
		out, err := NewLastViewedCardgroup(prefs, users).Set(authedCtx("caller"), id)
		require.NoError(t, err)
		require.Equal(t, SetLastViewedCardgroupOutcome{Validation: NewInputValidationInfo("cardgroupId", "cardgroup not found or not owned")}, out)
		require.Zero(t, prefs.called)
		require.Zero(t, users.calls)
	})
}
