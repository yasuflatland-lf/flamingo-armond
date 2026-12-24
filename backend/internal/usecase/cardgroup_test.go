package usecase

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/repository"
)

type mockCardgroupRepository struct {
	findResult *domain.Cardgroup
	findErr    error

	findByIDFn func(id string) (*domain.Cardgroup, error)

	lastFoundCardgroup *domain.Cardgroup

	// Rename mutates the same aggregate, so a later read cannot prove it ran before Update.
	nameAtUpdateCall domain.CardgroupName

	createErr      error
	capturedCreate *domain.Cardgroup

	events   []string
	lockTx   repository.Tx
	countTx  repository.Tx
	createTx repository.Tx
	lockErr  error

	updateResult  *domain.Cardgroup
	updateErr     error
	capturedPatch repository.CardgroupUpdate
	updateCalled  bool

	deleteErr    error
	deleteCalled bool

	findPageResult []*domain.Cardgroup
	findPageTotal  int64
	countFn        func(context.Context, string, *string) (int64, error)
	findPageErr    error
	countResult    int64
	countErr       error

	findPageCalls []findPageByOwnerCall
	countCalls    []countByOwnerCall
}

type findPageByOwnerCall struct {
	OwnerID string
	First   int
	Search  *string
}

type countByOwnerCall struct {
	OwnerID string
}

func (m *mockCardgroupRepository) FindByID(_ context.Context, id string) (*domain.Cardgroup, error) {
	if m.findByIDFn != nil {
		cg, err := m.findByIDFn(id)
		if err == nil {
			m.lastFoundCardgroup = cg
		}
		return cg, err
	}
	if m.findErr == nil {
		m.lastFoundCardgroup = m.findResult
	}
	return m.findResult, m.findErr
}

func (m *mockCardgroupRepository) CreateTx(_ context.Context, tx repository.Tx, cg *domain.Cardgroup) error {
	m.events = append(m.events, "create")
	m.createTx = tx
	m.capturedCreate = cg
	return m.createErr
}

func (m *mockCardgroupRepository) AcquireUserCardgroupLockTx(_ context.Context, tx repository.Tx, _ string) error {
	m.events = append(m.events, "lock")
	m.lockTx = tx
	return m.lockErr
}

func (m *mockCardgroupRepository) Update(_ context.Context, _ string, patch repository.CardgroupUpdate) (*domain.Cardgroup, error) {
	if m.lastFoundCardgroup != nil {
		m.nameAtUpdateCall = m.lastFoundCardgroup.Name
	}
	m.updateCalled = true
	m.capturedPatch = patch
	return m.updateResult, m.updateErr
}

func (m *mockCardgroupRepository) Delete(_ context.Context, _ string) error {
	m.deleteCalled = true
	return m.deleteErr
}

func (m *mockCardgroupRepository) FindPageByOwner(
	_ context.Context,
	ownerID string,
	_ *repository.CardgroupCursor,
	first int,
	search *string,
) ([]*domain.Cardgroup, error) {
	m.findPageCalls = append(m.findPageCalls, findPageByOwnerCall{
		OwnerID: ownerID,
		First:   first,
		Search:  search,
	})
	return m.findPageResult, m.findPageErr
}

func (m *mockCardgroupRepository) CountByOwnerMatching(ctx context.Context, ownerID string, search *string) (int64, error) {
	if m.countFn != nil {
		return m.countFn(ctx, ownerID, search)
	}
	return m.findPageTotal, nil
}

func (m *mockCardgroupRepository) CountByOwnerTx(_ context.Context, tx repository.Tx, ownerID string) (int64, error) {
	m.events = append(m.events, "count")
	m.countTx = tx
	m.countCalls = append(m.countCalls, countByOwnerCall{OwnerID: ownerID})
	return m.countResult, m.countErr
}

func cgAuthedCtx(sub string) context.Context {
	return auth.ContextWithUser(context.Background(), &auth.AuthUser{Sub: sub})
}

type mockAdminRoleTxReader struct {
	isAdmin bool
	err     error
	calls   int
	gotTx   repository.Tx
	gotUser string
	gotRole domain.RoleName
	onCall  func()
}

func (m *mockAdminRoleTxReader) HasRoleTx(_ context.Context, tx repository.Tx, userID string, role domain.RoleName) (bool, error) {
	m.calls++
	m.gotTx = tx
	m.gotUser = userID
	m.gotRole = role
	if m.onCall != nil {
		m.onCall()
	}
	return m.isAdmin, m.err
}

func TestNewCardgroupUsecase_PanicsOnNilAdminRoleReader(t *testing.T) {
	t.Parallel()
	defer func() {
		const want = "usecase: cardgroup: admin role reader is required"
		if got := recover(); got != want {
			t.Fatalf("constructor panic = %v, want %q", got, want)
		}
	}()

	NewCardgroupUsecase(nil, &mockCardgroupRepository{}, nil)
}

func TestCardgroupUsecase_Cardgroup_Anonymous(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	_, err := uc.Cardgroup(anonCtx(), "cg1")

	if err == nil {
		t.Fatal("expected error, got nil")
	}
	assertUnauthenticated(t, err)
}

func TestCardgroupUsecase_Cardgroup_NotFound_ReturnsNilNoError(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{findErr: repository.ErrNotFound}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	got, err := uc.Cardgroup(cgAuthedCtx("user-1"), "cg-missing")

	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil cardgroup, got: %+v", got)
	}
}

func TestCardgroupUsecase_Cardgroup_OwnerSeesOwn(t *testing.T) {
	t.Parallel()
	cg := &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "user-1", Name: "Mine"}
	repo := &mockCardgroupRepository{findResult: cg}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	got, err := uc.Cardgroup(cgAuthedCtx("user-1"), "cg1")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got == nil || got.ID != "cg1" {
		t.Fatalf("expected cardgroup cg1, got %+v", got)
	}
}

func TestCardgroupUsecase_Cardgroup_FindByIDRepoError_Wrapped(t *testing.T) {
	t.Parallel()

	repo := &mockCardgroupRepository{findErr: errors.New("db down")}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	cardgroup, err := uc.Cardgroup(cgAuthedCtx("user-1"), "cg1")
	require.Nil(t, cardgroup)
	assertInternalChain(t, err, "usecase: cardgroup: find by id")
	require.ErrorIs(t, err, repo.findErr)
}

func TestCardgroupUsecase_Cardgroup_FindByID_PropagatesCancelled(t *testing.T) {
	t.Parallel()

	repo := &mockCardgroupRepository{findErr: context.Canceled}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	cardgroup, err := uc.Cardgroup(cgAuthedCtx("user-1"), "cg1")

	if cardgroup != nil {
		t.Fatalf("expected nil cardgroup, got %+v", cardgroup)
	}
	assertCancelled(t, err)
	if err != context.Canceled {
		t.Fatalf("expected unwrapped context.Canceled, got %T: %v", err, err)
	}
}

// Callers must not be able to infer whether another user's cardgroup exists.
func TestCardgroupUsecase_Cardgroup_NonOwner_ReturnsNilNoError(t *testing.T) {
	t.Parallel()
	cg := &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "user-1", Name: "Mine"}
	repo := &mockCardgroupRepository{findResult: cg}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	got, err := uc.Cardgroup(cgAuthedCtx("user-2"), "cg1")

	if err != nil {
		t.Fatalf("expected no error (non-disclosure), got: %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil cardgroup for a non-owner, got: %+v", got)
	}
}

func TestCardgroupUsecase_Create_Anonymous(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	_, err := uc.Create(anonCtx(), CreateCardgroupInput{Name: "Hello"})

	if err == nil {
		t.Fatal("expected error, got nil")
	}
	assertUnauthenticated(t, err)
}

func TestCardgroupUsecase_Create_EmptyName_ValidationVariant(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	outcome, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: ""})

	if err != nil {
		t.Fatalf("expected nil error (validation goes to outcome), got: %v", err)
	}
	if outcome.Cardgroup != nil {
		t.Fatal("expected nil Cardgroup on validation failure")
	}
	if outcome.Validation == nil {
		t.Fatal("expected non-nil Validation on empty name")
	}
	if outcome.Validation.Field != "name" {
		t.Fatalf("expected Validation.Field=%q, got %q", "name", outcome.Validation.Field)
	}
	if repo.capturedCreate != nil {
		t.Fatal("repository.CreateTx must not be called on validation failure")
	}
}

func TestCardgroupUsecase_Create_TooLong_ValidationVariant(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	outcome, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: strings.Repeat("a", 101)})

	if err != nil {
		t.Fatalf("expected nil error (validation goes to outcome), got: %v", err)
	}
	if outcome.Cardgroup != nil {
		t.Fatal("expected nil Cardgroup on validation failure")
	}
	if outcome.Validation == nil {
		t.Fatal("expected non-nil Validation on too-long name")
	}
	if outcome.Validation.Field != "name" {
		t.Fatalf("expected Validation.Field=%q, got %q", "name", outcome.Validation.Field)
	}
	if repo.capturedCreate != nil {
		t.Fatal("repository.CreateTx must not be called on validation failure")
	}
}

func TestCardgroupUsecase_Create_Trims(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	outcome, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: "  Hello  "})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if outcome.Cardgroup == nil {
		t.Fatal("expected non-nil Cardgroup on success")
	}
	if outcome.Cardgroup.Name != "Hello" {
		t.Fatalf("expected trimmed name %q, got %q", "Hello", outcome.Cardgroup.Name)
	}
	if repo.capturedCreate == nil || repo.capturedCreate.Name != "Hello" {
		t.Fatal("expected repo.CreateTx to receive trimmed name")
	}
}

func TestCardgroupUsecase_Create_Success_AssignsOwnerToCaller(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	outcome, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: "My Group"})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if outcome.Cardgroup == nil {
		t.Fatal("expected non-nil Cardgroup on success")
	}
	if outcome.Cardgroup.OwnerID != "user-1" {
		t.Fatalf("expected OwnerID=%q, got %q", "user-1", outcome.Cardgroup.OwnerID)
	}
	if outcome.Cardgroup.ID == "" {
		t.Fatal("expected non-empty ID")
	}
	if repo.capturedCreate == nil {
		t.Fatal("expected repo.CreateTx to be called")
	}
	if repo.capturedCreate.OwnerID != "user-1" {
		t.Fatalf("expected repo.CreateTx called with OwnerID=%q, got %q", "user-1", repo.capturedCreate.OwnerID)
	}
	if repo.capturedCreate.ID == "" {
		t.Fatal("expected repo.CreateTx called with non-empty ID")
	}
}

func TestCardgroupUsecase_Create_StampsClockInstant(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 13, 8, 30, 0, 0, time.FixedZone("UTC+9", 9*60*60))
	repo := &mockCardgroupRepository{}
	uc := &cardgroupUsecase{
		clock: fixedClock{now: now},
		repo:  repo,
		roles: &mockAdminRoleTxReader{isAdmin: true},
	}

	_, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: "Mine"})
	require.NoError(t, err)
	require.NotNil(t, repo.capturedCreate)
	require.Equal(t, now.UTC(), repo.capturedCreate.CreatedAt)
	require.Equal(t, now.UTC(), repo.capturedCreate.UpdatedAt)
}

// A deleted account should trigger sign-out without paging an operator.
func TestCardgroupUsecase_Create_DeletedOwner_ReturnsUnauthenticated(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{createErr: repository.ErrCardgroupOwnerNotFound}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	_, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: "My Group"})

	assertUnauthenticated(t, err)
}

func TestCardgroupUsecase_Create_RepoError_Wrapped(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{createErr: errors.New("db died")}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	_, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: "My Group"})

	assertInternalChain(t, err, "usecase: cardgroup: create")
}

func TestCardgroupUsecase_Create_Property_AdmitsBelowQuota(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		count := rapid.IntRange(0, 10).Draw(t, "count")
		isAdmin := rapid.Bool().Draw(t, "isAdmin")
		repo := &mockCardgroupRepository{countResult: int64(count)}
		uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: isAdmin})

		outcome, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: "Group"})

		require.NoError(t, err)
		require.Nil(t, outcome.Validation)
		createCalls := 0
		for _, event := range repo.events {
			if event == "create" {
				createCalls++
			}
		}
		if !isAdmin && count >= domain.GeneralUserCardgroupLimit {
			require.Equal(t, &CardgroupLimitInfo{
				Limit:   domain.GeneralUserCardgroupLimit,
				Current: count,
			}, outcome.LimitReached)
			require.Nil(t, outcome.Cardgroup)
			require.Zero(t, createCalls)
		} else {
			require.Nil(t, outcome.LimitReached)
			require.NotNil(t, outcome.Cardgroup)
			require.Equal(t, 1, createCalls)
		}
	})
}

func TestCardgroupUsecase_Create_AdmissionFailures(t *testing.T) {
	t.Parallel()
	failure := errors.New("repository unavailable")
	tests := []struct {
		name     string
		roleErr  error
		countErr error
		step     string
	}{
		{name: "admin check failure", roleErr: failure, step: "read admin role"},
		{name: "admin check canceled", roleErr: context.Canceled},
		{name: "count failure", countErr: failure, step: "count owner cardgroups"},
		{name: "count canceled", countErr: context.Canceled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := &mockCardgroupRepository{countErr: tt.countErr}
			uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{err: tt.roleErr})

			outcome, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: "Group"})

			if tt.step != "" {
				assertInternalChain(t, err, tt.step)
			} else if err != context.Canceled {
				t.Fatalf("expected unwrapped context.Canceled, got %T: %v", err, err)
			}
			require.Equal(t, CreateCardgroupOutcome{}, outcome)
			require.NotContains(t, repo.events, "create")
		})
	}
}

func sentinelTxRunner(sentinel repository.Tx) repository.TxRunner {
	return func(_ context.Context, fn func(tx repository.Tx) error) error {
		return fn(sentinel)
	}
}

// The role check must see any demotion committed while waiting for the owner lock.
func TestCardgroupUsecase_Create_ReadsAdminRoleAfterOwnerLockOnSameTx(t *testing.T) {
	t.Parallel()

	sentinel := &fakeTx{}
	repo := &mockCardgroupRepository{countResult: 4}
	var eventsAtRoleRead []string
	roles := &mockAdminRoleTxReader{onCall: func() {
		eventsAtRoleRead = slices.Clone(repo.events)
	}}
	uc := NewCardgroupUsecase(sentinelTxRunner(sentinel), repo, roles)

	outcome, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: "Fifth"})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if outcome.Cardgroup == nil {
		t.Fatal("expected non-nil Cardgroup under the limit")
	}
	if !slices.Equal(eventsAtRoleRead, []string{"lock"}) {
		t.Fatalf("events at role read = %v, want [lock]", eventsAtRoleRead)
	}
	if roles.calls != 1 {
		t.Fatalf("HasRoleTx calls = %d, want 1", roles.calls)
	}
	if roles.gotTx != sentinel || repo.lockTx != sentinel || repo.countTx != sentinel || repo.createTx != sentinel {
		t.Fatal("lock, count, role read and create must all run on the same transaction")
	}
}

func TestCardgroupUsecase_Create_LockError_Wrapped(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{lockErr: errors.New("db: lock failed")}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{})

	_, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: "Group"})

	assertInternalChain(t, err, "usecase: cardgroup: create")
	if !slices.Equal(repo.events, []string{"lock"}) {
		t.Fatalf("events = %v, want [lock]", repo.events)
	}
}

func TestCardgroupUsecase_Create_LimitAndInvalidName_NameValidationFirst(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{countResult: domain.GeneralUserCardgroupLimit}
	roles := &mockAdminRoleTxReader{}
	uc := NewCardgroupUsecase(nil, repo, roles)

	outcome, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: ""})

	if err != nil {
		t.Fatalf("expected nil error (validation goes to outcome), got: %v", err)
	}
	if outcome.Validation == nil {
		t.Fatal("expected non-nil Validation when the name is invalid")
	}
	if outcome.Validation.Field != "name" {
		t.Fatalf("expected Validation.Field=%q, got %q", "name", outcome.Validation.Field)
	}
	if outcome.LimitReached != nil {
		t.Fatalf("expected nil LimitReached when name validation wins, got %+v", outcome.LimitReached)
	}
	if outcome.Cardgroup != nil {
		t.Fatal("expected nil Cardgroup on validation failure")
	}
	if roles.calls != 0 {
		t.Fatalf("expected HasRoleTx NOT to be called when name validation fails first, got %d calls", roles.calls)
	}
	if len(repo.countCalls) != 0 {
		t.Fatalf("expected CountByOwnerTx NOT to be called when name validation fails first, got %d calls", len(repo.countCalls))
	}
	if repo.capturedCreate != nil {
		t.Fatal("repository.CreateTx must not be called on validation failure")
	}
}

func TestCardgroupUsecase_Update_Anonymous(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	_, err := uc.Update(anonCtx(), "cg1", UpdateCardgroupInput{Name: ptr("New")})

	if err == nil {
		t.Fatal("expected error, got nil")
	}
	assertUnauthenticated(t, err)
}

func TestCardgroupUsecase_Update_NonOwner_NotFound(t *testing.T) {
	t.Parallel()
	cg := &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "user-1", Name: "Original"}
	repo := &mockCardgroupRepository{findResult: cg}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	out, err := uc.Update(cgAuthedCtx("user-2"), "cg1", UpdateCardgroupInput{Name: ptr("Hacked")})

	require.NoError(t, err)
	require.Equal(t, NewInputValidationInfo("id", "cardgroup not found"), out.Validation)
	require.False(t, repo.updateCalled)
}

func TestCardgroupUsecase_Update_NotFound(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{findErr: repository.ErrNotFound}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	out, err := uc.Update(cgAuthedCtx("user-1"), "cg-missing", UpdateCardgroupInput{Name: ptr("Anything")})

	require.NoError(t, err)
	require.Equal(t, NewInputValidationInfo("id", "cardgroup not found"), out.Validation)
	require.False(t, repo.updateCalled)
}

func TestCardgroupUsecase_Update_NameChange_Success(t *testing.T) {
	t.Parallel()
	existing := &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "user-1", Name: "Old"}
	updated := &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "user-1", Name: "New"}
	repo := &mockCardgroupRepository{findResult: existing, updateResult: updated}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	outcome, err := uc.Update(cgAuthedCtx("user-1"), "cg1", UpdateCardgroupInput{Name: ptr("New")})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if outcome.Cardgroup == nil {
		t.Fatal("expected non-nil Cardgroup on success")
	}
	if outcome.Cardgroup.Name != "New" {
		t.Fatalf("expected name %q, got %q", "New", outcome.Cardgroup.Name)
	}
	if outcome.Validation != nil {
		t.Fatalf("expected nil Validation on success, got %+v", outcome.Validation)
	}
	if !repo.updateCalled {
		t.Fatal("expected repo.Update to be called")
	}
	if repo.capturedPatch.Name == nil || *repo.capturedPatch.Name != "New" {
		t.Fatalf("expected patch.Name=%q, got %v", "New", repo.capturedPatch.Name)
	}
	if repo.lastFoundCardgroup == nil {
		t.Fatal("expected FindByID to have been called and captured the aggregate")
	}
	if repo.nameAtUpdateCall != domain.CardgroupName("New") {
		t.Fatalf("aggregate.Name must be %q at the moment repo.Update is called (Rename must precede repo.Update), got %q",
			"New", repo.nameAtUpdateCall)
	}
}

func TestCardgroupUsecase_Update_EmptyPatch_NoWrite(t *testing.T) {
	t.Parallel()
	existing := &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "user-1", Name: "Original"}
	repo := &mockCardgroupRepository{findResult: existing}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	outcome, err := uc.Update(cgAuthedCtx("user-1"), "cg1", UpdateCardgroupInput{Name: nil})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if outcome.Cardgroup == nil || outcome.Cardgroup.Name != "Original" {
		t.Fatalf("expected existing row returned, got %+v", outcome)
	}
	if outcome.Validation != nil {
		t.Fatalf("expected nil Validation on empty patch, got %+v", outcome.Validation)
	}
	if repo.updateCalled {
		t.Fatal("expected repo.Update NOT to be called for empty patch")
	}
}

func TestCardgroupUsecase_Update_EmptyName_ValidationVariant(t *testing.T) {
	t.Parallel()
	existing := &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "user-1", Name: "Original"}
	repo := &mockCardgroupRepository{findResult: existing}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	outcome, err := uc.Update(cgAuthedCtx("user-1"), "cg1", UpdateCardgroupInput{Name: ptr("")})

	if err != nil {
		t.Fatalf("expected nil error (validation goes to outcome), got: %v", err)
	}
	if outcome.Cardgroup != nil {
		t.Fatal("expected nil Cardgroup on validation failure")
	}
	if outcome.Validation == nil {
		t.Fatal("expected non-nil Validation on empty name")
	}
	if outcome.Validation.Field != "name" {
		t.Fatalf("expected Validation.Field=%q, got %q", "name", outcome.Validation.Field)
	}
	if repo.updateCalled {
		t.Fatal("repository.Update must not be called on validation failure")
	}
}

func TestCardgroupUsecase_Update_TooLongName_ValidationVariant(t *testing.T) {
	t.Parallel()
	existing := &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "user-1", Name: "Original"}
	repo := &mockCardgroupRepository{findResult: existing}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	outcome, err := uc.Update(cgAuthedCtx("user-1"), "cg1", UpdateCardgroupInput{Name: ptr(strings.Repeat("a", 101))})

	if err != nil {
		t.Fatalf("expected nil error (validation goes to outcome), got: %v", err)
	}
	if outcome.Cardgroup != nil {
		t.Fatal("expected nil Cardgroup on validation failure")
	}
	if outcome.Validation == nil {
		t.Fatal("expected non-nil Validation on too-long name")
	}
	if outcome.Validation.Field != "name" {
		t.Fatalf("expected Validation.Field=%q, got %q", "name", outcome.Validation.Field)
	}
	if repo.updateCalled {
		t.Fatal("repository.Update must not be called on validation failure")
	}
}

func TestCardgroupUsecase_Update_RepoError_InfraChannel(t *testing.T) {
	t.Parallel()
	existing := &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "user-1", Name: "Original"}
	repo := &mockCardgroupRepository{
		findResult: existing,
		updateErr:  errors.New("db: connection lost"),
	}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	_, err := uc.Update(cgAuthedCtx("user-1"), "cg1", UpdateCardgroupInput{Name: ptr("New")})

	if err == nil {
		t.Fatal("expected error from repo, got nil")
	}
	assertInternalChain(t, err, "usecase: cardgroup: update")
}

// Wrapping context.Canceled breaks downstream equality checks.
func TestCardgroupUsecase_Update_FindByIDCancelled_IdentityPreserved(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{findErr: context.Canceled}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	_, err := uc.Update(cgAuthedCtx("user-1"), "cg1", UpdateCardgroupInput{Name: ptr("New")})

	assertCancelled(t, err)
	if err != context.Canceled {
		t.Fatalf("expected unwrapped context.Canceled, got %T: %v", err, err)
	}
	if repo.updateCalled {
		t.Fatal("expected repo.Update NOT to be called when FindByID is cancelled")
	}
}

func TestCardgroupUsecase_Delete_Anonymous(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	err := uc.Delete(anonCtx(), "cg1")

	if err == nil {
		t.Fatal("expected error, got nil")
	}
	assertUnauthenticated(t, err)
}

func TestCardgroupUsecase_Delete_NonOwner_NotFound(t *testing.T) {
	t.Parallel()
	cg := &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "user-1", Name: "Mine"}
	repo := &mockCardgroupRepository{findResult: cg}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	err := uc.Delete(cgAuthedCtx("user-2"), "cg1")

	assertValidationError(t, err, "id", "cardgroup not found")
	if repo.deleteCalled {
		t.Fatal("expected repo.Delete NOT to be called for non-owner")
	}
}

func TestCardgroupUsecase_Delete_NotFound(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{findErr: repository.ErrNotFound}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	err := uc.Delete(cgAuthedCtx("user-1"), "cg-missing")

	assertValidationError(t, err, "id", "cardgroup not found")
}

func TestCardgroupUsecase_Delete_Success(t *testing.T) {
	t.Parallel()
	cg := &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "user-1", Name: "Mine"}
	repo := &mockCardgroupRepository{findResult: cg}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	err := uc.Delete(cgAuthedCtx("user-1"), "cg1")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !repo.deleteCalled {
		t.Fatal("expected repo.Delete to be called")
	}
}

func TestCardgroupUsecase_Delete_RepoError_Wrapped(t *testing.T) {
	t.Parallel()

	repo := &mockCardgroupRepository{
		findResult: &domain.Cardgroup{ID: "cg1", OwnerID: "user-1", Name: "Mine"},
		deleteErr:  errors.New("db down"),
	}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	err := uc.Delete(cgAuthedCtx("user-1"), "cg1")
	assertInternalChain(t, err, "usecase: cardgroup: delete")
	require.ErrorIs(t, err, repo.deleteErr)
}

func TestCardgroupUsecase_Delete_FindByIDCancelled_IdentityPreserved(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{findErr: context.Canceled}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	err := uc.Delete(cgAuthedCtx("user-1"), "cg1")

	assertCancelled(t, err)
	if err != context.Canceled {
		t.Fatalf("expected unwrapped context.Canceled, got %T: %v", err, err)
	}
	if repo.deleteCalled {
		t.Fatal("expected repo.Delete NOT to be called when FindByID is cancelled")
	}
}

func TestCardgroupUC_ConnectionGuards_AfterAlone(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	after := idCursor("cursor-a")
	_, err := uc.ListCardgroupsByOwnerConnection(cgAuthedCtx("user-1"), CardgroupConnectionInput{
		After: after,
	})

	assertValidationError(t, err, "after", "after requires first")
	if len(repo.findPageCalls) != 0 {
		t.Fatalf("page query must not run, got %d calls", len(repo.findPageCalls))
	}
}

func TestCardgroupUC_Connection_FirstPage(t *testing.T) {
	t.Parallel()

	cgs := []*domain.Cardgroup{
		{ID: "cg1", OwnerID: "user-1", Name: "Alpha"},
		{ID: "cg2", OwnerID: "user-1", Name: "Beta"},
		{ID: "cg3", OwnerID: "user-1", Name: "Gamma"},
	}
	repo := &mockCardgroupRepository{
		findPageResult: cgs,
		findPageTotal:  3,
	}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	first := 2
	out, err := uc.ListCardgroupsByOwnerConnection(cgAuthedCtx("user-1"), CardgroupConnectionInput{
		First: &first,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total := mustCountTotal(t, out.CountTotal); total != 3 {
		t.Fatalf("TotalCount = %d, want 3", total)
	}
	if len(out.Items) != 2 {
		t.Fatalf("len(Items) = %d, want 2 (trailing row trimmed)", len(out.Items))
	}
	if !out.HasNext {
		t.Fatal("HasNext = false, want true (overflow row detected)")
	}
	if out.HasPrev {
		t.Fatal("HasPrev = true, want false (no after cursor on page 1)")
	}
	if out.StartCur != "cg1" {
		t.Fatalf("StartCur = %q, want %q", out.StartCur, "cg1")
	}
	if out.EndCur != "cg2" {
		t.Fatalf("EndCur = %q, want %q", out.EndCur, "cg2")
	}
}

func TestCardgroupUC_Connection_CountError(t *testing.T) {
	t.Parallel()
	failure := errors.New("count failed")
	for _, cause := range []error{failure, context.Canceled, context.DeadlineExceeded} {
		t.Run(cause.Error(), func(t *testing.T) {
			calls := 0
			repo := &mockCardgroupRepository{}
			repo.countFn = func(ctx context.Context, ownerID string, search *string) (int64, error) {
				calls++
				require.Equal(t, t.Context(), ctx)
				require.Equal(t, repo.findPageCalls[0].OwnerID, ownerID)
				require.Equal(t, repo.findPageCalls[0].Search, search)
				return 0, cause
			}
			uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{})
			out, err := uc.ListCardgroupsByOwnerConnection(cgAuthedCtx("user-1"), CardgroupConnectionInput{Search: strPtr("apple")})
			require.NoError(t, err)
			require.Len(t, repo.findPageCalls, 1)
			require.Equal(t, "user-1", repo.findPageCalls[0].OwnerID)
			require.Equal(t, strPtr("apple"), repo.findPageCalls[0].Search)
			require.Zero(t, calls)

			_, err = out.CountTotal(t.Context())
			require.Equal(t, 1, calls)
			if cause == failure {
				require.ErrorIs(t, err, cause)
				require.EqualError(t, err, "usecase: cardgroup: count by owner: "+cause.Error())
			} else {
				require.Equal(t, cause, err)
			}
		})
	}
}

func TestCardgroupUC_Connection_Search(t *testing.T) {
	t.Parallel()

	matched := []*domain.Cardgroup{
		{ID: "cg1", OwnerID: "user-1", Name: "apple"},
	}
	repo := &mockCardgroupRepository{
		findPageResult: matched,
		findPageTotal:  1,
	}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	first := 10
	search := "app"
	out, err := uc.ListCardgroupsByOwnerConnection(cgAuthedCtx("user-1"), CardgroupConnectionInput{
		First:  &first,
		Search: &search,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	require.Len(t, repo.findPageCalls, 1)
	require.NotNil(t, repo.findPageCalls[0].Search)
	require.Equal(t, "app", *repo.findPageCalls[0].Search)
	if total := mustCountTotal(t, out.CountTotal); total != 1 {
		t.Fatalf("TotalCount = %d, want 1", total)
	}
	if len(out.Items) != 1 {
		t.Fatalf("len(Items) = %d, want 1", len(out.Items))
	}
	if out.Items[0].Name != "apple" {
		t.Fatalf("Items[0].Name = %q, want %q", out.Items[0].Name, "apple")
	}
}

func TestCardgroupUC_Connection_Anonymous(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	first := 10
	_, err := uc.ListCardgroupsByOwnerConnection(anonCtx(), CardgroupConnectionInput{First: &first})
	assertUnauthenticated(t, err)
	if len(repo.findPageCalls) != 0 {
		t.Fatalf("expected no FindPageByOwner calls for anon ctx, got %d", len(repo.findPageCalls))
	}
}

func TestCardgroupUC_Connection_PageSize_Clamp(t *testing.T) {
	t.Parallel()

	repo := &mockCardgroupRepository{
		findPageResult: []*domain.Cardgroup{},
		countResult:    0,
	}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	first := 200
	_, err := uc.ListCardgroupsByOwnerConnection(cgAuthedCtx("u1"), CardgroupConnectionInput{
		First: &first,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.findPageCalls[0].First != maxPageSize+1 {
		t.Fatalf("expected first=maxPageSize+1=%d, got %d",
			maxPageSize+1, repo.findPageCalls[0].First)
	}
}

func TestCardgroupUC_Connection_CursorHydration_RepoError_Internal(t *testing.T) {
	t.Parallel()

	repo := &mockCardgroupRepository{findErr: errors.New("db dead")}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	first := 5
	after := idCursor("cg-cursor")
	_, err := uc.ListCardgroupsByOwnerConnection(cgAuthedCtx("u1"), CardgroupConnectionInput{
		First: &first,
		After: after,
	})
	assertInternalChain(t, err, "usecase: cardgroup: hydrate cursor")
}

func TestCardgroupUC_Connection_FindPageRepoError_Internal(t *testing.T) {
	t.Parallel()

	repo := &mockCardgroupRepository{
		findPageErr: errors.New("db dead"),
	}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	first := 5
	_, err := uc.ListCardgroupsByOwnerConnection(cgAuthedCtx("u1"), CardgroupConnectionInput{
		First: &first,
	})
	assertInternalChain(t, err, "usecase: cardgroup: find page by owner")
}

func TestTranslateCardgroupNameErr_DefaultArm(t *testing.T) {
	t.Parallel()

	err := translateCardgroupNameErr(errors.New("surprise"))
	assertInternalChain(t, err, "usecase: translate cardgroup name error")
}
