package usecase

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/repository"
)

// mockCardgroupRepository is a manual test double for CardgroupRepository.
type mockCardgroupRepository struct {
	// FindByID
	findResult *domain.Cardgroup
	findErr    error

	// findByIDFn, when non-nil, takes precedence over (findResult, findErr)
	// and lets a test return different rows for different cursor IDs (used
	// by the cross-orderBy cursor-hydration tests).
	findByIDFn func(id string) (*domain.Cardgroup, error)

	// lastFoundCardgroup is set to the aggregate returned by the most recent
	// successful FindByID call. Update tests use this to verify that the
	// aggregate's Name was mutated by Rename before repo.Update is called.
	lastFoundCardgroup *domain.Cardgroup

	// nameAtUpdateCall snapshots lastFoundCardgroup.Name at the moment Update is
	// invoked. Rename mutates the aggregate referenced by lastFoundCardgroup, so a
	// post-hoc read always sees the post-Rename value; capturing here proves the
	// mutation preceded the repository call.
	nameAtUpdateCall domain.CardgroupName

	// CreateTx
	createErr      error
	capturedCreate *domain.Cardgroup

	// events records the quota-transaction calls in order ("lock", "count",
	// "create"); lockTx/countTx/createTx capture the handle each one received.
	events   []string
	lockTx   *gorm.DB
	countTx  *gorm.DB
	createTx *gorm.DB
	lockErr  error

	// Update
	updateResult  *domain.Cardgroup
	updateErr     error
	capturedPatch repository.CardgroupUpdate
	updateCalled  bool

	// Delete
	deleteErr    error
	deleteCalled bool

	// FindPageByOwner / CountByOwnerTx — used by pagination and quota tests.
	// findPageTotal is the filtered totalCount FindPageByOwner returns
	// alongside the page rows (the connection path reads its total from here).
	// countResult/countErr back CountByOwnerTx (the quota check on Create).
	findPageResult []*domain.Cardgroup
	findPageTotal  int64
	findPageErr    error
	countResult    int64
	countErr       error

	// Captured arguments from the last FindPageByOwner / CountByOwnerTx calls.
	// These let pagination tests assert that the +1 fetch trick and the cursor
	// hydration reach the repository correctly.
	findPageCalls []findPageByOwnerCall
	countCalls    []countByOwnerCall
}

type findPageByOwnerCall struct {
	OwnerID string
	After   *repository.CardgroupCursor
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

func (m *mockCardgroupRepository) CreateTx(_ context.Context, tx *gorm.DB, cg *domain.Cardgroup) error {
	m.events = append(m.events, "create")
	m.createTx = tx
	m.capturedCreate = cg
	return m.createErr
}

func (m *mockCardgroupRepository) AcquireUserCardgroupLockTx(_ context.Context, tx *gorm.DB, _ string) error {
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

// FindPageByOwner returns findPageResult/findPageTotal/findPageErr when set;
// otherwise nil/0/nil. Each call is captured in findPageCalls so tests can
// assert on the arguments the usecase forwarded (e.g. first+1, cursor
// hydration).
func (m *mockCardgroupRepository) FindPageByOwner(
	_ context.Context,
	ownerID string,
	after *repository.CardgroupCursor,
	first int,
	search *string,
) ([]*domain.Cardgroup, int64, error) {
	m.findPageCalls = append(m.findPageCalls, findPageByOwnerCall{
		OwnerID: ownerID,
		After:   after,
		First:   first,
		Search:  search,
	})
	return m.findPageResult, m.findPageTotal, m.findPageErr
}

// CountByOwnerTx returns countResult/countErr when set; otherwise 0, nil.
func (m *mockCardgroupRepository) CountByOwnerTx(_ context.Context, tx *gorm.DB, ownerID string) (int64, error) {
	m.events = append(m.events, "count")
	m.countTx = tx
	m.countCalls = append(m.countCalls, countByOwnerCall{OwnerID: ownerID})
	return m.countResult, m.countErr
}

// --- helpers (authedCtx, anonCtx, ptr) are defined in user_test.go;
// assertion helpers (assertUnauthenticated, assertValidationError,
// assertForbidden, assertCancelled, assertInternalChain) live in
// helpers_test.go. ---

// cgAuthedCtx is a convenience wrapper for cardgroup tests.
func cgAuthedCtx(sub string) context.Context {
	return auth.ContextWithUser(context.Background(), &auth.AuthUser{Sub: sub})
}

// mockAdminRoleTxReader counts calls, records the transaction from the latest
// call, and runs onCall if set before returning.
type mockAdminRoleTxReader struct {
	isAdmin bool
	err     error
	calls   int
	gotTx   repository.Tx
	onCall  func()
}

func (m *mockAdminRoleTxReader) HasRoleTx(_ context.Context, tx repository.Tx, _ string, _ domain.RoleName) (bool, error) {
	m.calls++
	m.gotTx = tx
	if m.onCall != nil {
		m.onCall()
	}
	return m.isAdmin, m.err
}

// --- Cardgroup tests ---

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

// TestCardgroupUsecase_Cardgroup_NonOwner_ReturnsNilNoError pins the
// non-disclosure collapse: a foreign-owned cardgroup returns the same (nil, nil)
// shape as a missing row (TestCardgroupUsecase_Cardgroup_NotFound_ReturnsNilNoError),
// so an authenticated caller cannot tell "exists but owned by someone else" from
// "does not exist" and the query is not an existence oracle.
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

// --- Create tests ---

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

// TestCardgroupUsecase_Create_DeletedOwner_ReturnsUnauthenticated pins the
// deleted-account path: the repository classifies the owner-FK violation as
// ErrCardgroupOwnerNotFound and the usecase must translate it to
// ucerr.ErrUnauthenticated so the caller is signed out instead of seeing an
// operator-paging INTERNAL error.
func TestCardgroupUsecase_Create_DeletedOwner_ReturnsUnauthenticated(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{createErr: repository.ErrCardgroupOwnerNotFound}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	_, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: "My Group"})

	assertUnauthenticated(t, err)
}

// TestCardgroupUsecase_Create_RepoError_Wrapped keeps the generic failure path
// distinct from the deleted-owner classification above.
func TestCardgroupUsecase_Create_RepoError_Wrapped(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{createErr: errors.New("db died")}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	_, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: "My Group"})

	assertInternalChain(t, err, "usecase: cardgroup: create")
}

// --- Create per-user cardgroup-limit tests ---

// TestCardgroupUsecase_Create_GeneralUser_UnderLimit_Succeeds verifies that a
// non-admin owner holding 4 cardgroups (below the limit of 5) can create one
// more: the outcome carries the new Cardgroup and LimitReached stays nil.
func TestCardgroupUsecase_Create_GeneralUser_UnderLimit_Succeeds(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{countResult: 4}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{})

	outcome, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: "Fifth"})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if outcome.Cardgroup == nil {
		t.Fatal("expected non-nil Cardgroup when under the limit")
	}
	if outcome.LimitReached != nil {
		t.Fatalf("expected nil LimitReached under the limit, got %+v", outcome.LimitReached)
	}
	if repo.capturedCreate == nil {
		t.Fatal("expected repo.CreateTx to be called when under the limit")
	}
}

// TestCardgroupUsecase_Create_GeneralUser_AtLimit_Rejected verifies that a
// non-admin owner already holding 5 cardgroups (the limit) is rejected via the
// LimitReached outcome, and repo.CreateTx is NOT called.
func TestCardgroupUsecase_Create_GeneralUser_AtLimit_Rejected(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{countResult: domain.GeneralUserCardgroupLimit}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{})

	outcome, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: "Sixth"})

	if err != nil {
		t.Fatalf("expected nil error (limit goes to outcome), got: %v", err)
	}
	if outcome.Cardgroup != nil {
		t.Fatalf("expected nil Cardgroup at the limit, got %+v", outcome.Cardgroup)
	}
	if outcome.LimitReached == nil {
		t.Fatal("expected non-nil LimitReached at the limit")
	}
	if outcome.LimitReached.Limit != domain.GeneralUserCardgroupLimit {
		t.Fatalf("expected LimitReached.Limit=%d, got %d", domain.GeneralUserCardgroupLimit, outcome.LimitReached.Limit)
	}
	if outcome.LimitReached.Current != domain.GeneralUserCardgroupLimit {
		t.Fatalf("expected LimitReached.Current=%d, got %d", domain.GeneralUserCardgroupLimit, outcome.LimitReached.Current)
	}
	if repo.capturedCreate != nil {
		t.Fatal("repository.CreateTx must not be called when the limit is reached")
	}
}

// TestCardgroupUsecase_Create_GeneralUser_AboveLimit_Rejected pins the
// "existing 6+ users: reject-new-only" behaviour: an owner already holding 6
// cardgroups (above the cap of 5) is rejected and LimitReached.Current reports
// the real count rather than the cap.
func TestCardgroupUsecase_Create_GeneralUser_AboveLimit_Rejected(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{countResult: 6}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{})

	outcome, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: "Seventh"})

	if err != nil {
		t.Fatalf("expected nil error (limit goes to outcome), got: %v", err)
	}
	if outcome.LimitReached == nil {
		t.Fatal("expected non-nil LimitReached above the limit")
	}
	if outcome.LimitReached.Current != 6 {
		t.Fatalf("expected LimitReached.Current=6 (real count, not the cap), got %d", outcome.LimitReached.Current)
	}
	if repo.capturedCreate != nil {
		t.Fatal("repository.CreateTx must not be called when above the limit")
	}
}

// TestCardgroupUsecase_Create_Admin_AtLimit_Succeeds verifies that an admin
// still takes the owner lock and counts cardgroups before inserting past the cap.
func TestCardgroupUsecase_Create_Admin_AtLimit_Succeeds(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{countResult: domain.GeneralUserCardgroupLimit}
	roles := &mockAdminRoleTxReader{isAdmin: true}
	uc := NewCardgroupUsecase(nil, repo, roles)

	outcome, err := uc.Create(cgAuthedCtx("admin-1"), CreateCardgroupInput{Name: "AdminGroup"})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if outcome.Cardgroup == nil {
		t.Fatal("expected non-nil Cardgroup for admin owner")
	}
	if outcome.LimitReached != nil {
		t.Fatalf("expected nil LimitReached for admin owner, got %+v", outcome.LimitReached)
	}
	if !slices.Equal(repo.events, []string{"lock", "count", "create"}) {
		t.Fatalf("events = %v, want [lock count create]", repo.events)
	}
}

// TestCardgroupUsecase_Create_AdminRoleReadError_Wrapped verifies that a non-context
// error from HasRoleTx propagates wrapped with the "usecase: cardgroup: check
// admin" prefix and that repo.CreateTx is not reached.
func TestCardgroupUsecase_Create_AdminRoleReadError_Wrapped(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{}
	roles := &mockAdminRoleTxReader{err: errors.New("auth: lookup failed")}
	uc := NewCardgroupUsecase(nil, repo, roles)

	_, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: "Group"})

	if err == nil {
		t.Fatal("expected error from HasRoleTx, got nil")
	}
	assertInternalChain(t, err, "usecase: cardgroup: check admin")
	if repo.capturedCreate != nil {
		t.Fatal("repository.CreateTx must not be called when HasRoleTx fails")
	}
}

// TestCardgroupUsecase_Create_CountByOwnerError_Wrapped verifies that a
// non-context error from CountByOwnerTx propagates wrapped with the "usecase:
// cardgroup: create" prefix.
func TestCardgroupUsecase_Create_CountByOwnerError_Wrapped(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{countErr: errors.New("db: count failed")}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{})

	_, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: "Group"})

	if err == nil {
		t.Fatal("expected error from CountByOwnerTx, got nil")
	}
	assertInternalChain(t, err, "usecase: cardgroup: create")
	if repo.capturedCreate != nil {
		t.Fatal("repository.CreateTx must not be called when CountByOwnerTx fails")
	}
}

// sentinelTxRunner hands fn one fixed non-nil handle so tests can assert every
// quota-transaction call received the same transaction.
func sentinelTxRunner(sentinel *gorm.DB) txRunner {
	return func(_ context.Context, fn func(tx repository.Tx) error) error {
		return fn(sentinel)
	}
}

// TestCardgroupUsecase_Create_GeneralUser_LocksCountsAndCreatesOnOneTx pins the
// fix for the concurrent-create race: a non-admin create takes the per-owner
// lock, counts, and inserts, in that order, on one transaction.
func TestCardgroupUsecase_Create_GeneralUser_LocksCountsAndCreatesOnOneTx(t *testing.T) {
	t.Parallel()
	sentinel := &gorm.DB{}
	repo := &mockCardgroupRepository{countResult: 4}
	uc := newCardgroupUsecaseWithTx(sentinelTxRunner(sentinel), repo, &mockAdminRoleTxReader{})

	outcome, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: "Fifth"})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if outcome.Cardgroup == nil {
		t.Fatal("expected non-nil Cardgroup under the limit")
	}
	if !slices.Equal(repo.events, []string{"lock", "count", "create"}) {
		t.Fatalf("events = %v, want [lock count create]", repo.events)
	}
	if repo.lockTx != sentinel || repo.countTx != sentinel || repo.createTx != sentinel {
		t.Fatal("lock, count and create must all run on the same transaction")
	}
}

// TestCardgroupUsecase_Create_ReadsAdminRoleAfterOwnerLockOnSameTx checks that HasRoleTx runs after the owner lock and count,
// on the same transaction as CreateTx, so it sees a demotion committed while waiting for the lock.
func TestCardgroupUsecase_Create_ReadsAdminRoleAfterOwnerLockOnSameTx(t *testing.T) {
	t.Parallel()

	sentinel := &gorm.DB{}
	repo := &mockCardgroupRepository{countResult: 4}
	var eventsAtRoleRead []string
	roles := &mockAdminRoleTxReader{onCall: func() {
		eventsAtRoleRead = slices.Clone(repo.events)
	}}
	uc := newCardgroupUsecaseWithTx(sentinelTxRunner(sentinel), repo, roles)

	outcome, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: "Fifth"})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if outcome.Cardgroup == nil {
		t.Fatal("expected non-nil Cardgroup under the limit")
	}
	if !slices.Equal(eventsAtRoleRead, []string{"lock", "count"}) {
		t.Fatalf("events at role read = %v, want [lock count]", eventsAtRoleRead)
	}
	if roles.calls != 1 {
		t.Fatalf("HasRoleTx calls = %d, want 1", roles.calls)
	}
	if roles.gotTx != sentinel || repo.lockTx != sentinel || repo.countTx != sentinel || repo.createTx != sentinel {
		t.Fatal("lock, count, role read and create must all run on the same transaction")
	}
}

// TestCardgroupUsecase_Create_GeneralUser_AtLimit_NoInsertOnTx verifies that at
// the limit the transaction takes the lock and counts but never inserts.
func TestCardgroupUsecase_Create_GeneralUser_AtLimit_NoInsertOnTx(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{countResult: 5}
	uc := newCardgroupUsecaseWithTx(sentinelTxRunner(&gorm.DB{}), repo, &mockAdminRoleTxReader{})

	outcome, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: "Sixth"})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !slices.Equal(repo.events, []string{"lock", "count"}) {
		t.Fatalf("events = %v, want [lock count]", repo.events)
	}
	if outcome.LimitReached == nil || *outcome.LimitReached != (CardgroupLimitInfo{Limit: 5, Current: 5}) {
		t.Fatalf("LimitReached = %+v, want {Limit:5 Current:5}", outcome.LimitReached)
	}
}

// TestCardgroupUsecase_Create_LockError_Wrapped verifies that a lock failure
// propagates wrapped with the create prefix and stops before the count.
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

// TestCardgroupUsecase_Create_AdminRoleReadCancelled_IdentityPreserved verifies that
// a context.Canceled returned from HasRoleTx is propagated with its identity
// intact (errors.Is matches) and is NOT wrapped — the resolver matches the
// cancellation via errors.Is, which an eris wrap would defeat.
func TestCardgroupUsecase_Create_AdminRoleReadCancelled_IdentityPreserved(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{}
	roles := &mockAdminRoleTxReader{err: context.Canceled}
	uc := NewCardgroupUsecase(nil, repo, roles)

	_, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: "Group"})

	if err == nil {
		t.Fatal("expected context.Canceled, got nil")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected errors.Is(err, context.Canceled)=true, got %v (%T)", err, err)
	}
	// Identity preserved means the returned error IS context.Canceled, not an
	// eris wrap around it.
	if err != context.Canceled {
		t.Fatalf("expected the unwrapped context.Canceled, got %v (%T)", err, err)
	}
	if repo.capturedCreate != nil {
		t.Fatal("repository.CreateTx must not be called when HasRoleTx is cancelled")
	}
}

// TestCardgroupUsecase_Create_LimitAndInvalidName_NameValidationFirst pins the
// ordering: name validation runs BEFORE the limit check. With an invalid name
// and a count that would otherwise trip the limit, the outcome carries
// Validation (not LimitReached), and neither HasRoleTx nor CountByOwnerTx is
// consulted.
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

// --- Update tests ---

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

func TestCardgroupUsecase_Update_NonOwner_Unauthenticated(t *testing.T) {
	t.Parallel()
	cg := &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "user-1", Name: "Original"}
	repo := &mockCardgroupRepository{findResult: cg}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	_, err := uc.Update(cgAuthedCtx("user-2"), "cg1", UpdateCardgroupInput{Name: ptr("Hacked")})

	if err == nil {
		t.Fatal("expected error, got nil")
	}
	assertUnauthenticated(t, err)
}

func TestCardgroupUsecase_Update_NotFound_Unauthenticated(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{findErr: repository.ErrNotFound}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	_, err := uc.Update(cgAuthedCtx("user-1"), "cg-missing", UpdateCardgroupInput{Name: ptr("Anything")})

	if err == nil {
		t.Fatal("expected error, got nil")
	}
	assertUnauthenticated(t, err)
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
	// nameAtUpdateCall snapshots aggregate.Name inside the mock's Update method
	// at call time. If Rename had been moved after repo.Update, this snapshot
	// would still hold the original name, so the assertion below catches both
	// "Rename removed" and "Rename after repo.Update" regressions.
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

// TestCardgroupUsecase_Update_FindByIDCancelled_IdentityPreserved pins the
// context-cancellation contract for the Update ownership lookup now that it
// routes through the shared findOwnedCardgroup seam. assertCancelled proves the
// chain still matches; the bare-identity check (err == context.Canceled) proves
// the seam does not eris.Wrap the sentinel, so the resolver's Cancelled routing
// and any == comparison downstream keep working.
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

// --- Delete tests ---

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

func TestCardgroupUsecase_Delete_NonOwner_Unauthenticated(t *testing.T) {
	t.Parallel()
	cg := &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "user-1", Name: "Mine"}
	repo := &mockCardgroupRepository{findResult: cg}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	err := uc.Delete(cgAuthedCtx("user-2"), "cg1")

	if err == nil {
		t.Fatal("expected error, got nil")
	}
	assertUnauthenticated(t, err)
	if repo.deleteCalled {
		t.Fatal("expected repo.Delete NOT to be called for non-owner")
	}
}

func TestCardgroupUsecase_Delete_NotFound_Unauthenticated(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{findErr: repository.ErrNotFound}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	err := uc.Delete(cgAuthedCtx("user-1"), "cg-missing")

	if err == nil {
		t.Fatal("expected error, got nil")
	}
	assertUnauthenticated(t, err)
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

// TestCardgroupUsecase_Delete_FindByIDCancelled_IdentityPreserved pins the
// context-cancellation contract for the Delete ownership lookup now that it
// routes through authorizeCardgroupOrUnauthenticated (ownership.go). The inline
// gate this replaced eris.Wrapped a cancelled FindByID; the shared helper passes
// it through unwrapped, so assertCancelled plus the bare-identity check keep the
// resolver's Cancelled routing intact.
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

// ---------------------------------------------------------------------------
// ListCardgroupsByOwnerConnection — after-requires-first guard
// ---------------------------------------------------------------------------

// TestCardgroupUC_ConnectionGuards_AfterAlone verifies that an after cursor
// without a positive first is rejected with BAD_USER_INPUT on "after" before any
// repository call.
func TestCardgroupUC_ConnectionGuards_AfterAlone(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	after := "cursor-a"
	_, err := uc.ListCardgroupsByOwnerConnection(cgAuthedCtx("user-1"), CardgroupConnectionInput{
		After: &after,
	})

	assertValidationError(t, err, "after", "after requires first")
	if len(repo.findPageCalls) != 0 {
		t.Fatalf("page query must not run, got %d calls", len(repo.findPageCalls))
	}
}

// ---------------------------------------------------------------------------
// ListCardgroupsByOwnerConnection — cross-tenant cursor test
// ---------------------------------------------------------------------------

// TestCardgroupUC_Connection_CursorFromOtherOwner_BadUserInput verifies that
// passing a cursor (cardgroup ID) belonging to a different owner is rejected
// with BAD_USER_INPUT rather than leaking the existence of foreign cardgroups.
func TestCardgroupUC_Connection_CursorFromOtherOwner_BadUserInput(t *testing.T) {
	t.Parallel()

	// The cursor ID maps to a cardgroup owned by owner-A, not owner-B.
	foreignCG := &domain.Cardgroup{ID: domain.CardgroupID("cg-owner-a"), OwnerID: "owner-a", Name: "Foreign"}
	repo := &mockCardgroupRepository{findResult: foreignCG}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	first := 5
	after := "cg-owner-a"
	_, err := uc.ListCardgroupsByOwnerConnection(cgAuthedCtx("owner-b"), CardgroupConnectionInput{
		First: &first,
		After: &after,
	})

	assertValidationError(t, err, "after", "")
}

// ---------------------------------------------------------------------------
// ListCardgroupsByOwnerConnection — happy-path tests
// ---------------------------------------------------------------------------

// TestCardgroupUC_Connection_FirstPage verifies the basic forward page-1
// scenario: 3 cardgroups in the repo, first=2 → 2 edges returned, hasNextPage
// true, totalCount 3.
func TestCardgroupUC_Connection_FirstPage(t *testing.T) {
	t.Parallel()

	cgs := []*domain.Cardgroup{
		{ID: "cg1", OwnerID: "user-1", Name: "Alpha"},
		{ID: "cg2", OwnerID: "user-1", Name: "Beta"},
		// The third row is the "+1" the usecase requests to detect hasNextPage.
		{ID: "cg3", OwnerID: "user-1", Name: "Gamma"},
	}
	// The mock returns all 3 rows (simulating repo returning first+1=3 rows)
	// plus the filtered total FindPageByOwner now carries.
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
	if out.TotalCount != 3 {
		t.Fatalf("TotalCount = %d, want 3", out.TotalCount)
	}
	if len(out.Cardgroups) != 2 {
		t.Fatalf("len(Cardgroups) = %d, want 2 (trailing row trimmed)", len(out.Cardgroups))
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

// TestCardgroupUC_Connection_Search verifies that a search filter is forwarded
// to the repository and the totalCount reflects the filtered count.
func TestCardgroupUC_Connection_Search(t *testing.T) {
	t.Parallel()

	// Only "apple" matches the search; "banana" is absent from the page result.
	// findPageTotal is the filtered count FindPageByOwner returns, so the
	// connection's totalCount reflects the search rather than the owner total.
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
	if out.TotalCount != 1 {
		t.Fatalf("TotalCount = %d, want 1", out.TotalCount)
	}
	if len(out.Cardgroups) != 1 {
		t.Fatalf("len(Cardgroups) = %d, want 1", len(out.Cardgroups))
	}
	if out.Cardgroups[0].Name != "apple" {
		t.Fatalf("Cardgroups[0].Name = %q, want %q", out.Cardgroups[0].Name, "apple")
	}
}

// ---------------------------------------------------------------------------
// ListCardgroupsByOwnerConnection — additional coverage tests
// ---------------------------------------------------------------------------

// TestCardgroupUC_Connection_Anonymous verifies that an unauthenticated context
// short-circuits with UNAUTHENTICATED before any repository call.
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

// TestCardgroupUC_Connection_FirstPage_AssertFirstPlusOne verifies that the
// usecase requests first+1 from the repository so the +1 fetch trick can
// detect hasNextPage. This locks down the guard against a future refactor
// that drops the increment.
func TestCardgroupUC_Connection_FirstPage_AssertFirstPlusOne(t *testing.T) {
	t.Parallel()

	cgs := []*domain.Cardgroup{
		{ID: "cg1", OwnerID: "u1", Name: "A"},
		{ID: "cg2", OwnerID: "u1", Name: "B"},
		{ID: "cg3", OwnerID: "u1", Name: "C"},
	}
	repo := &mockCardgroupRepository{findPageResult: cgs, countResult: 3}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	first := 2
	_, err := uc.ListCardgroupsByOwnerConnection(cgAuthedCtx("u1"), CardgroupConnectionInput{
		First: &first,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(repo.findPageCalls) != 1 {
		t.Fatalf("expected 1 FindPageByOwner call, got %d", len(repo.findPageCalls))
	}
	if repo.findPageCalls[0].First != 3 {
		t.Fatalf("expected repo.First=first+1=3, got %d", repo.findPageCalls[0].First)
	}
}

// TestCardgroupUC_Connection_FixedOrdering_UpdatedAtDesc verifies that every
// page is served under the fixed (updated_at, DESC) ordering.
func TestCardgroupUC_Connection_FixedOrdering_UpdatedAtDesc(t *testing.T) {
	t.Parallel()

	repo := &mockCardgroupRepository{
		findPageResult: []*domain.Cardgroup{},
		countResult:    0,
	}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	first := 5
	out, err := uc.ListCardgroupsByOwnerConnection(cgAuthedCtx("u1"), CardgroupConnectionInput{
		First: &first,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := PageOrdering{OrderBy: "updated_at", Direction: "DESC"}
	if out.Ordering != want {
		t.Fatalf("expected ordering %+v, got %+v", want, out.Ordering)
	}
}

// TestCardgroupUC_Connection_DefaultPageSize_WhenAllNil verifies that when
// neither first nor after is supplied, the resolveStandardPageSize default of
// 20 is used.
func TestCardgroupUC_Connection_DefaultPageSize_WhenAllNil(t *testing.T) {
	t.Parallel()

	repo := &mockCardgroupRepository{
		findPageResult: []*domain.Cardgroup{},
		countResult:    0,
	}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	_, err := uc.ListCardgroupsByOwnerConnection(cgAuthedCtx("u1"), CardgroupConnectionInput{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// defaultPageSize is 20; the +1 fetch trick brings it to 21.
	if repo.findPageCalls[0].First != defaultPageSize+1 {
		t.Fatalf("expected first=defaultPageSize+1=%d, got %d",
			defaultPageSize+1, repo.findPageCalls[0].First)
	}
}

// TestCardgroupUC_Connection_PageSize_Clamp verifies that an out-of-range
// first is clamped to maxPageSize before the +1 fetch is added.
func TestCardgroupUC_Connection_PageSize_Clamp(t *testing.T) {
	t.Parallel()

	repo := &mockCardgroupRepository{
		findPageResult: []*domain.Cardgroup{},
		countResult:    0,
	}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	first := 200 // above maxPageSize=100
	_, err := uc.ListCardgroupsByOwnerConnection(cgAuthedCtx("u1"), CardgroupConnectionInput{
		First: &first,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// 200 -> clamped to 100 -> repo sees 100+1=101 (= pageCap).
	if repo.findPageCalls[0].First != maxPageSize+1 {
		t.Fatalf("expected first=maxPageSize+1=%d, got %d",
			maxPageSize+1, repo.findPageCalls[0].First)
	}
}

// TestCardgroupUC_Connection_PageSize_NegativeFirst verifies that a negative
// first is clamped to 0 (the +1 fetch trick is also skipped because wantFirst
// would have been 0).
func TestCardgroupUC_Connection_PageSize_NegativeFirst(t *testing.T) {
	t.Parallel()

	repo := &mockCardgroupRepository{
		findPageResult: []*domain.Cardgroup{},
		countResult:    0,
	}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	first := -5
	_, err := uc.ListCardgroupsByOwnerConnection(cgAuthedCtx("u1"), CardgroupConnectionInput{
		First: &first,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.findPageCalls[0].First != 0 {
		t.Fatalf("expected first=0 (negative clamped), got %d", repo.findPageCalls[0].First)
	}
}

// TestCardgroupUC_Connection_CursorHydration_UpdatedAt verifies a v1 cursor
// hydrates the fixed updated_at ordering column from the looked-up row.
func TestCardgroupUC_Connection_CursorHydration_UpdatedAt(t *testing.T) {
	t.Parallel()

	updated := time.Date(2024, 6, 7, 8, 9, 10, 0, time.UTC)
	cursorCG := &domain.Cardgroup{ID: domain.CardgroupID("cg-cursor"), OwnerID: "u1", Name: "X", UpdatedAt: updated}
	repo := &mockCardgroupRepository{
		findResult:     cursorCG,
		findPageResult: []*domain.Cardgroup{},
		countResult:    0,
	}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	first := 5
	after := "cg-cursor"
	_, err := uc.ListCardgroupsByOwnerConnection(cgAuthedCtx("u1"), CardgroupConnectionInput{
		First: &first,
		After: &after,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := repo.findPageCalls[0].After
	if got == nil || got.UpdatedAt == nil {
		t.Fatal("expected hydrated UpdatedAt pointer on cursor")
	}
	if !got.UpdatedAt.Equal(updated) {
		t.Fatalf("expected UpdatedAt=%v, got %v", updated, *got.UpdatedAt)
	}
}

// TestCardgroupUC_Connection_CursorHydration_NotFound_BadUserInput verifies
// that a missing cursor surfaces BAD_USER_INPUT(field=after), so the caller
// cannot probe foreign cardgroup IDs.
func TestCardgroupUC_Connection_CursorHydration_NotFound_BadUserInput(t *testing.T) {
	t.Parallel()

	repo := &mockCardgroupRepository{findErr: repository.ErrNotFound}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	first := 5
	after := "cg-missing"
	_, err := uc.ListCardgroupsByOwnerConnection(cgAuthedCtx("u1"), CardgroupConnectionInput{
		First: &first,
		After: &after,
	})
	assertValidationError(t, err, "after", "")
}

// TestCardgroupUC_Connection_CursorHydration_RepoError_Internal verifies that
// a non-NotFound repo error during cursor hydration surfaces INTERNAL.
func TestCardgroupUC_Connection_CursorHydration_RepoError_Internal(t *testing.T) {
	t.Parallel()

	repo := &mockCardgroupRepository{findErr: errors.New("db dead")}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	first := 5
	after := "cg-cursor"
	_, err := uc.ListCardgroupsByOwnerConnection(cgAuthedCtx("u1"), CardgroupConnectionInput{
		First: &first,
		After: &after,
	})
	assertInternalChain(t, err, "usecase: cardgroup: hydrate cursor")
}

// TestCardgroupUC_Connection_FindPageRepoError_Internal verifies that an
// unexpected repository error from FindPageByOwner surfaces INTERNAL.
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

// ---------------------------------------------------------------------------
// resolveCardgroupCursor — direct unit tests for branches that are hard to
// reach end-to-end.
// ---------------------------------------------------------------------------

// TestResolveCardgroupCursor_NilCursor verifies that a nil/empty cursorID
// short-circuits with (nil, nil) — the caller branch that means "no cursor".
func TestResolveCardgroupCursor_NilCursor(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	c, err := uc.(*cardgroupUsecase).resolveCardgroupCursor(
		context.Background(),
		nil, "u1", "after",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c != nil {
		t.Fatalf("expected nil cursor for nil ID, got %+v", c)
	}

	empty := ""
	c, err = uc.(*cardgroupUsecase).resolveCardgroupCursor(
		context.Background(),
		&empty, "u1", "after",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c != nil {
		t.Fatalf("expected nil cursor for empty ID, got %+v", c)
	}
}

// TestResolveCardgroupCursor_OtherOwner verifies the cross-tenant guard rejects
// a cursor naming another owner's cardgroup as BAD_USER_INPUT(after).
func TestResolveCardgroupCursor_OtherOwner(t *testing.T) {
	t.Parallel()

	foreignCG := &domain.Cardgroup{ID: domain.CardgroupID("cg-x"), OwnerID: "owner-a", Name: "Foreign"}
	repo := &mockCardgroupRepository{findResult: foreignCG}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	id := "cg-x"
	_, err := uc.(*cardgroupUsecase).resolveCardgroupCursor(
		context.Background(),
		&id, "owner-b", "after",
	)
	assertValidationError(t, err, "after", "")
}

// TestTranslateCardgroupNameErr_DefaultArm verifies the default switch arm
// (an unexpected non-domain error) maps to INTERNAL.
func TestTranslateCardgroupNameErr_DefaultArm(t *testing.T) {
	t.Parallel()

	err := translateCardgroupNameErr(errors.New("surprise"))
	assertInternalChain(t, err, "usecase: translate cardgroup name error")
}

// TestResolveCardgroupCursor_MalformedV1_ReturnsBadUserInput verifies that a
// "v1:" envelope with an invalid base64 payload is rejected with BAD_USER_INPUT
// rather than INTERNAL. The cursor package marks the error as a decode failure;
// the usecase must map it to the correct GraphQL code.
func TestResolveCardgroupCursor_MalformedV1_ReturnsBadUserInput(t *testing.T) {
	t.Parallel()

	repo := &mockCardgroupRepository{}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	malformed := "v1:!!!not-base64!!!"
	_, err := uc.(*cardgroupUsecase).resolveCardgroupCursor(
		context.Background(),
		&malformed, "u1", "after",
	)
	assertValidationError(t, err, "after", "")
}

// TestResolveCardgroupCursor_V1EncodedID verifies backward-compat: a v1
// encoded cursor decodes to the raw ID and the DB lookup proceeds with that ID.
func TestResolveCardgroupCursor_V1EncodedID(t *testing.T) {
	t.Parallel()

	cg := &domain.Cardgroup{ID: domain.CardgroupID("cg-cursor"), OwnerID: "u1", Name: "X"}
	repo := &mockCardgroupRepository{findResult: cg}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	// Encode the raw ID into the v1 envelope the way the resolver would.
	encoded := "v1:Y2ctY3Vyc29y" // base64.RawURLEncoding.EncodeToString([]byte("cg-cursor"))
	c, err := uc.(*cardgroupUsecase).resolveCardgroupCursor(
		context.Background(),
		&encoded, "u1", "after",
	)
	if err != nil {
		t.Fatalf("unexpected error for v1 encoded cursor: %v", err)
	}
	if c == nil {
		t.Fatal("expected non-nil cursor, got nil")
	}
	if c.ID != "cg-cursor" {
		t.Fatalf("expected decoded ID=cg-cursor, got %q", c.ID)
	}
}

// ---------------------------------------------------------------------------
// lockCardgroupQuotaTx — direct unit tests for the shared quota helper.
// ---------------------------------------------------------------------------

// TestLockCardgroupQuotaTx_UnderLimit verifies that an owner below the limit
// returns (nil, nil) after taking the lock and counting.
func TestLockCardgroupQuotaTx_UnderLimit(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{countResult: domain.GeneralUserCardgroupLimit - 1}

	info, err := lockCardgroupQuotaTx(context.Background(), repo, nil, "user-1")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info != nil {
		t.Fatalf("expected nil LimitInfo below the limit, got %+v", info)
	}
	if !slices.Equal(repo.events, []string{"lock", "count"}) {
		t.Fatalf("events = %v, want [lock count]", repo.events)
	}
}

// TestLockCardgroupQuotaTx_AtOrOverLimit verifies that an owner at or above the
// limit returns a non-nil CardgroupLimitInfo with the cap and the real count.
func TestLockCardgroupQuotaTx_AtOrOverLimit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		count int64
		want  CardgroupLimitInfo
	}{
		{name: "at limit", count: 5, want: CardgroupLimitInfo{Limit: 5, Current: 5}},
		{name: "over limit", count: 6, want: CardgroupLimitInfo{Limit: 5, Current: 6}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo := &mockCardgroupRepository{countResult: tc.count}

			info, err := lockCardgroupQuotaTx(context.Background(), repo, nil, "user-1")

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if info == nil || *info != tc.want {
				t.Fatalf("info = %+v, want %+v", info, tc.want)
			}
		})
	}
}

// TestLockCardgroupQuotaTx_LockError_Wrapped verifies that a non-context lock
// error is wrapped with the helper's unprefixed message and that the count is
// never reached.
func TestLockCardgroupQuotaTx_LockError_Wrapped(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{lockErr: errors.New("db: lock failed")}

	_, err := lockCardgroupQuotaTx(context.Background(), repo, nil, "user-1")

	assertInternalChain(t, err, "acquire owner cardgroup lock")
	if len(repo.countCalls) != 0 {
		t.Fatalf("expected no count after a lock failure, got %d calls", len(repo.countCalls))
	}
}

// TestLockCardgroupQuotaTx_CountError_Wrapped verifies that a non-context count
// error is wrapped with the helper's unprefixed message.
func TestLockCardgroupQuotaTx_CountError_Wrapped(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{countErr: errors.New("db: count failed")}

	_, err := lockCardgroupQuotaTx(context.Background(), repo, nil, "user-1")

	assertInternalChain(t, err, "count owner cardgroups")
}

// TestLockCardgroupQuotaTx_ContextErrors_IdentityPreserved verifies that a
// context error from either the lock or the count passes through unwrapped:
// the returned error IS the sentinel, not an eris wrap around it.
func TestLockCardgroupQuotaTx_ContextErrors_IdentityPreserved(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		repo *mockCardgroupRepository
		want error
	}{
		{name: "LockCancelled", repo: &mockCardgroupRepository{lockErr: context.Canceled}, want: context.Canceled},
		{name: "CountCancelled", repo: &mockCardgroupRepository{countErr: context.Canceled}, want: context.Canceled},
		{name: "CountDeadlineExceeded", repo: &mockCardgroupRepository{countErr: context.DeadlineExceeded}, want: context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			info, err := lockCardgroupQuotaTx(context.Background(), tc.repo, nil, "user-1")

			if err != tc.want {
				t.Fatalf("expected the unwrapped %v, got %v (%T)", tc.want, err, err)
			}
			if info != nil {
				t.Fatalf("expected nil LimitInfo on a context error, got %+v", info)
			}
		})
	}
}

// TestCardgroupUsecase_Create_CountByOwnerCancelled_IdentityPreserved verifies
// that a context.Canceled returned from CountByOwnerTx propagates with its
// identity intact (errors.Is matches and err == context.Canceled, NOT an eris
// wrap) and that repo.CreateTx is not reached. The admin stub reports isAdmin=false
// so the count query is reached and injects the cancellation.
func TestCardgroupUsecase_Create_CountByOwnerCancelled_IdentityPreserved(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{countErr: context.Canceled}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{})

	outcome, err := uc.Create(cgAuthedCtx("user-1"), CreateCardgroupInput{Name: "Group"})

	if err == nil {
		t.Fatal("expected context.Canceled, got nil")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected errors.Is(err, context.Canceled)=true, got %v (%T)", err, err)
	}
	// Identity preserved: the returned error IS context.Canceled, not an eris wrap.
	if err != context.Canceled {
		t.Fatalf("expected the unwrapped context.Canceled, got %v (%T)", err, err)
	}
	// The outcome must be the zero value — no LimitReached, no Cardgroup.
	if outcome.LimitReached != nil {
		t.Fatalf("expected nil LimitReached on cancellation, got %+v", outcome.LimitReached)
	}
	if outcome.Cardgroup != nil {
		t.Fatalf("expected nil Cardgroup on cancellation, got %+v", outcome.Cardgroup)
	}
	if repo.capturedCreate != nil {
		t.Fatal("repository.CreateTx must not be called when CountByOwnerTx is cancelled")
	}
}

// TestCardgroupUC_Connection_CursorFindByIDCancelled pins the cursor-hydration
// FindByID wrap site (resolveCardgroupCursor): a context.Canceled surfaced while
// hydrating the cursor must reach the caller unwrapped so the resolver routes it
// to Cancelled via errors.Is. assertCancelled alone is too weak — errors.Is walks
// the eris chain, so it passes even for eris.Wrap(context.Canceled, ...); the bare
// err == context.Canceled check pins that no wrap snuck in. See
// docs/backend/error-wrapping/pin-unwrapped-context-error-with-identity-check.md.
func TestCardgroupUC_Connection_CursorFindByIDCancelled(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepository{findErr: context.Canceled}
	uc := NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})

	first := 5
	after := "cur-1"
	_, err := uc.ListCardgroupsByOwnerConnection(cgAuthedCtx("user-1"), CardgroupConnectionInput{
		First: &first,
		After: &after,
	})

	assertCancelled(t, err)
	if err != context.Canceled {
		t.Fatalf("expected unwrapped context.Canceled, got %v", err)
	}
}
