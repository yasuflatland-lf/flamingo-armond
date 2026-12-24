package usecase

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

type mockAdminUserRepository struct {
	users      map[string]*domain.User
	findErr    error
	findCalls  int
	lastFindID string

	updateTxErr                 error
	capturedTxPatch             repository.UserUpdate
	updateTxCalls               int
	lastUpdateTxID              string
	lastUpdateTxExpectedVersion int64

	cursorResult *repository.UserCursor
	cursorErr    error
	cursorCalls  int
	lastCursorID string

	listResult     []*domain.User
	listTotal      int64
	countFn        func(context.Context, *string) (int64, error)
	listErr        error
	listCalls      int
	lastListAfter  *repository.UserCursor
	lastListFirst  int
	lastListSearch *string

	deleteAuthErr    error
	deleteAuthCalls  int
	lastDeleteAuthID string
}

func (m *mockAdminUserRepository) FindByID(_ context.Context, id string) (*domain.User, error) {
	m.findCalls++
	m.lastFindID = id
	if m.findErr != nil {
		return nil, m.findErr
	}
	if u, ok := m.users[id]; ok {
		return u, nil
	}
	return nil, repository.ErrNotFound
}

func (m *mockAdminUserRepository) UpdateTxVersioned(_ context.Context, _ repository.Tx, id string, patch repository.UserUpdate, expectedVersion int64) error {
	m.updateTxCalls++
	m.lastUpdateTxID = id
	m.capturedTxPatch = patch
	m.lastUpdateTxExpectedVersion = expectedVersion
	if m.updateTxErr != nil {
		return m.updateTxErr
	}
	if _, ok := m.users[id]; ok {
		return nil
	}
	return repository.ErrNotFound
}

func (m *mockAdminUserRepository) FindCursor(_ context.Context, id string) (*repository.UserCursor, error) {
	m.cursorCalls++
	m.lastCursorID = id
	return m.cursorResult, m.cursorErr
}

func (m *mockAdminUserRepository) ListPage(
	_ context.Context,
	after *repository.UserCursor,
	first int,
	search *string,
) ([]*domain.User, error) {
	m.listCalls++
	m.lastListAfter = after
	m.lastListFirst = first
	m.lastListSearch = search
	if m.listErr != nil {
		return nil, m.listErr
	}
	return m.listResult, nil
}

func (m *mockAdminUserRepository) CountMatching(ctx context.Context, search *string) (int64, error) {
	if m.countFn != nil {
		return m.countFn(ctx, search)
	}
	return m.listTotal, nil
}

func (m *mockAdminUserRepository) DeleteAuthUserTx(_ context.Context, _ repository.Tx, id string) error {
	m.deleteAuthCalls++
	m.lastDeleteAuthID = id
	return m.deleteAuthErr
}

type mockAdminRoleRepository struct {
	roles       map[string]*domain.Role
	findErr     error
	findCalls   int
	lastFindIDs []string
}

func (m *mockAdminRoleRepository) FindByIDsTx(_ context.Context, _ repository.Tx, ids []string) (map[string]*domain.Role, error) {
	m.findCalls++
	m.lastFindIDs = append([]string(nil), ids...)
	if m.findErr != nil {
		return nil, m.findErr
	}
	out := make(map[string]*domain.Role, len(ids))
	for _, id := range ids {
		if r, ok := m.roles[id]; ok {
			out[id] = r
		}
	}
	return out, nil
}

type mockAdminUserRoleRepository struct {
	setErr         error
	setCalls       int
	lastSetUID     string
	lastSetRoleIDs []string

	hasRoleByUser map[string]bool
	hasRoleErr    map[string]error
	hasRoleCalls  int
	// Checking the lock only at count time could miss an unlocked membership read.
	lockCallsAtHasRole int

	adminCount int64
	countErr   error
	lockErr    error
	// The advisory lock must already be held when counting admins.
	lockCalls        int
	countCalls       int
	lockCallsAtCount int
}

func (m *mockAdminUserRoleRepository) SetUserRolesTx(_ context.Context, _ repository.Tx, userID string, roleIDs []string) error {
	m.setCalls++
	m.lastSetUID = userID
	m.lastSetRoleIDs = append([]string(nil), roleIDs...)
	return m.setErr
}

func (m *mockAdminUserRoleRepository) HasRoleTx(_ context.Context, _ repository.Tx, userID string, _ domain.RoleName) (bool, error) {
	m.hasRoleCalls++
	m.lockCallsAtHasRole = m.lockCalls
	if err := m.hasRoleErr[userID]; err != nil {
		return false, err
	}
	return m.hasRoleByUser[userID], nil
}

func (m *mockAdminUserRoleRepository) AcquireAdminRoleLockTx(_ context.Context, _ repository.Tx) error {
	m.lockCalls++
	return m.lockErr
}

func (m *mockAdminUserRoleRepository) CountAdminsTx(_ context.Context, _ repository.Tx) (int64, error) {
	m.countCalls++
	m.lockCallsAtCount = m.lockCalls
	return m.adminCount, m.countErr
}

type adminAuthChecker struct {
	admins map[string]bool
	err    error
	calls  int
}

func (a *adminAuthChecker) IsAdmin(_ context.Context, userID string) (bool, error) {
	a.calls++
	if a.err != nil {
		return false, a.err
	}
	return a.admins[userID], nil
}

func buildAdminUC(
	users *mockAdminUserRepository,
	roles *mockAdminRoleRepository,
	userRoles *mockAdminUserRoleRepository,
	authChk AdminChecker,
) (AdminUserUsecase, *mockAdminUserRepository, *mockAdminRoleRepository, *mockAdminUserRoleRepository) {
	if users == nil {
		users = &mockAdminUserRepository{}
	}
	if roles == nil {
		roles = &mockAdminRoleRepository{}
	}
	if userRoles == nil {
		userRoles = &mockAdminUserRoleRepository{}
	}
	if authChk == nil {
		authChk = &adminAuthChecker{}
	}
	if checker, ok := authChk.(*adminAuthChecker); ok {
		if userRoles.hasRoleByUser == nil {
			userRoles.hasRoleByUser = make(map[string]bool)
		}
		for id, admin := range checker.admins {
			if _, set := userRoles.hasRoleByUser[id]; !set {
				userRoles.hasRoleByUser[id] = admin
			}
		}
	}
	uc := NewAdminUser(nil, users, roles, userRoles, NewAdminGate(authChk, userRoles)).(*adminUserUsecase)
	uc.tx = adminUserTxRunner()
	return uc, users, roles, userRoles
}

func adminUserTxRunner() repository.TxRunner {
	return func(_ context.Context, fn func(tx repository.Tx) error) error {
		return fn(&fakeTx{})
	}
}

func adminCallerCtx(uid string) context.Context {
	return authedCtx(uid)
}

func TestAdminUser_NonAdminForbidden(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		call func(uc AdminUserUsecase) error
	}{
		{
			name: "List",
			call: func(uc AdminUserUsecase) error {
				_, err := uc.List(adminCallerCtx("u1"), nil, nil, nil)
				return err
			},
		},
		{
			name: "Get",
			call: func(uc AdminUserUsecase) error {
				_, err := uc.Get(adminCallerCtx("u1"), "any")
				return err
			},
		},
		{
			name: "EditUser",
			call: func(uc AdminUserUsecase) error {
				_, err := uc.EditUser(adminCallerCtx("u1"), "any", AdminEditUserInput{})
				return err
			},
		},
		{
			name: "DeleteUser",
			call: func(uc AdminUserUsecase) error {
				return uc.DeleteUser(adminCallerCtx("u1"), "any")
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			authChk := &adminAuthChecker{admins: map[string]bool{}}
			users := &mockAdminUserRepository{}
			userRoles := &mockAdminUserRoleRepository{}
			uc, _, _, _ := buildAdminUC(users, nil, userRoles, authChk)

			err := tc.call(uc)
			assertForbidden(t, err, "")

			if users.findCalls+users.updateTxCalls+users.listCalls != 0 {
				t.Fatalf("expected no user repo calls, got find=%d updateTx=%d list=%d",
					users.findCalls, users.updateTxCalls, users.listCalls)
			}
			if userRoles.setCalls != 0 {
				t.Fatalf("expected no role repo writes, got set=%d", userRoles.setCalls)
			}
		})
	}
}

func TestAdminUser_List_CountError(t *testing.T) {
	t.Parallel()
	failure := errors.New("count failed")
	for _, cause := range []error{failure, context.Canceled, context.DeadlineExceeded} {
		t.Run(cause.Error(), func(t *testing.T) {
			calls := 0
			repo := &mockAdminUserRepository{}
			repo.countFn = func(ctx context.Context, search *string) (int64, error) {
				calls++
				require.Equal(t, t.Context(), ctx)
				require.Equal(t, repo.lastListSearch, search)
				return 0, cause
			}
			authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
			uc, _, _, _ := buildAdminUC(repo, nil, nil, authChk)
			out, err := uc.List(adminCallerCtx("admin-1"), nil, nil, strPtr("alice"))
			require.NoError(t, err)
			require.Equal(t, 1, repo.listCalls)
			require.Equal(t, strPtr("alice"), repo.lastListSearch)
			require.Zero(t, calls)

			_, err = out.CountTotal(t.Context())
			require.Equal(t, 1, calls)
			if cause == failure {
				require.ErrorIs(t, err, cause)
				require.EqualError(t, err, "usecase: admin user: list: count: "+cause.Error())
			} else {
				require.Equal(t, cause, err)
			}
		})
	}
}

func TestAdminUser_List_Page1(t *testing.T) {
	t.Parallel()

	page := []*domain.User{
		{ID: domain.UserID("u-aaa")},
		{ID: domain.UserID("u-bbb")},
		{ID: domain.UserID("u-ccc")},
	}
	users := &mockAdminUserRepository{listResult: page, listTotal: 3}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _, _, _ := buildAdminUC(users, nil, nil, authChk)

	out, err := uc.List(adminCallerCtx("admin-1"), nil, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total := mustCountTotal(t, out.CountTotal); total != 3 {
		t.Fatalf("TotalCount = %d, want 3", total)
	}
	if len(out.Items) != 3 {
		t.Fatalf("len(Items) = %d, want 3", len(out.Items))
	}
	for i, usr := range out.Items {
		if usr != page[i] {
			t.Fatalf("Users[%d] mismatch", i)
		}
	}
	if out.HasNext {
		t.Fatal("HasNext = true, want false (under-fill page)")
	}
	if out.HasPrev {
		t.Fatal("HasPrev = true, want false (no after cursor)")
	}
	if out.StartCur != "u-aaa" {
		t.Fatalf("StartCur = %q, want u-aaa", out.StartCur)
	}
	if out.EndCur != "u-ccc" {
		t.Fatalf("EndCur = %q, want u-ccc", out.EndCur)
	}
	if users.lastListFirst != maxPageSize+1 {
		t.Fatalf("repo first arg = %d, want %d", users.lastListFirst, maxPageSize+1)
	}
}

func TestAdminUser_List_ForwardPage2(t *testing.T) {
	t.Parallel()

	page := []*domain.User{
		{ID: domain.UserID("u-2")},
		{ID: domain.UserID("u-3")},
		{ID: domain.UserID("u-4")},
	}
	cursor := &repository.UserCursor{ID: "u-1", CreatedAt: time.Now().UTC()}
	users := &mockAdminUserRepository{listResult: page, listTotal: 10, cursorResult: cursor}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _, _, _ := buildAdminUC(users, nil, nil, authChk)

	after := idCursor("u-1")
	out, err := uc.List(adminCallerCtx("admin-1"), intPtr(2), after, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(out.Items) != 2 {
		t.Fatalf("len(Items) = %d, want 2 (trailing row trimmed)", len(out.Items))
	}
	if string(out.Items[0].ID) != "u-2" || string(out.Items[1].ID) != "u-3" {
		t.Fatalf("users = %v, want [u-2, u-3]", out.Items)
	}
	if !out.HasNext {
		t.Fatal("HasNext = false, want true (extra row present)")
	}
	if !out.HasPrev {
		t.Fatal("HasPrev = false, want true (after cursor supplied)")
	}
	if users.lastListFirst != 3 {
		t.Fatalf("repo first arg = %d, want 3 (2+1)", users.lastListFirst)
	}
	require.Equal(t, 1, users.cursorCalls)
	require.Equal(t, "u-1", users.lastCursorID)
	require.Equal(t, cursor, users.lastListAfter)
}

func TestAdminUser_List_BadCursor_After(t *testing.T) {
	t.Parallel()

	users := &mockAdminUserRepository{cursorErr: repository.ErrNotFound}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _, _, _ := buildAdminUC(users, nil, nil, authChk)

	stale := "00000000-0000-0000-0000-000000000000"
	_, err := uc.List(adminCallerCtx("admin-1"), intPtr(5), idCursor(stale), nil)
	assertValidationError(t, err, "after", "cursor not found")
	require.Equal(t, 1, users.cursorCalls)
	require.Equal(t, stale, users.lastCursorID)
	require.Zero(t, users.listCalls)
}

func TestAdminUser_List_CursorLookupError_IsInternal(t *testing.T) {
	t.Parallel()

	users := &mockAdminUserRepository{cursorErr: errors.New("lookup failed")}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _, _, _ := buildAdminUC(users, nil, nil, authChk)

	_, err := uc.List(adminCallerCtx("admin-1"), intPtr(5), idCursor("u-1"), nil)
	assertInternalChain(t, err, "usecase: admin user: list: hydrate cursor")
	require.ErrorIs(t, err, users.cursorErr)
	require.Zero(t, users.listCalls)
}

func TestAdminUser_List_CursorLookupCancelled_PassesThroughUnwrapped(t *testing.T) {
	t.Parallel()

	users := &mockAdminUserRepository{cursorErr: context.Canceled}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _, _, _ := buildAdminUC(users, nil, nil, authChk)

	_, err := uc.List(adminCallerCtx("admin-1"), intPtr(5), idCursor("u-1"), nil)
	require.Same(t, context.Canceled, err)
	require.Zero(t, users.listCalls)
}

func TestAdminUser_List_MalformedCursor_After(t *testing.T) {
	t.Parallel()

	users := &mockAdminUserRepository{}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _, _, _ := buildAdminUC(users, nil, nil, authChk)

	after := &PageCursor{Malformed: true}
	_, err := uc.List(adminCallerCtx("admin-1"), intPtr(5), after, nil)
	assertValidationError(t, err, "after", "invalid cursor")
	require.Zero(t, users.cursorCalls)
	if users.listCalls != 0 {
		t.Fatalf("malformed cursor must be rejected before ListPage, got %d calls", users.listCalls)
	}
}

func TestAdminUser_List_V2Cursor_Rejected(t *testing.T) {
	t.Parallel()

	users := &mockAdminUserRepository{}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _, _, _ := buildAdminUC(users, nil, nil, authChk)

	cur := orderedCursor("00000000-0000-0000-0000-000000000000", PageOrdering{OrderBy: "sort_order", Direction: "ASC"}, "1")

	_, err := uc.List(adminCallerCtx("admin-1"), intPtr(5), cur, nil)
	assertValidationError(t, err, "after", "cursor does not match the requested ordering")
	require.Zero(t, users.cursorCalls)
	if users.listCalls != 0 {
		t.Fatalf("v2 cursor must be rejected before ListPage, got %d calls", users.listCalls)
	}
}

func TestAdminUser_List_FirstNegative(t *testing.T) {
	t.Parallel()

	users := &mockAdminUserRepository{}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _, _, _ := buildAdminUC(users, nil, nil, authChk)

	_, err := uc.List(adminCallerCtx("admin-1"), intPtr(-1), nil, nil)
	assertValidationError(t, err, "first", "")
}

func TestAdminUser_List_FirstOverCap(t *testing.T) {
	t.Parallel()

	users := &mockAdminUserRepository{}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _, _, _ := buildAdminUC(users, nil, nil, authChk)

	_, err := uc.List(adminCallerCtx("admin-1"), intPtr(maxPageSize+1), nil, nil)
	assertValidationError(t, err, "first", "")
}

func TestAdminUser_List_FirstZero_TotalCountOnly(t *testing.T) {
	t.Parallel()

	users := &mockAdminUserRepository{listTotal: 7}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _, _, _ := buildAdminUC(users, nil, nil, authChk)

	out, err := uc.List(adminCallerCtx("admin-1"), intPtr(0), nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if users.listCalls != 1 || users.lastListFirst != 0 {
		t.Fatalf("want one ListPage call with first=0, got calls=%d first=%d", users.listCalls, users.lastListFirst)
	}
	if total := mustCountTotal(t, out.CountTotal); len(out.Items) != 0 || total != 7 {
		t.Fatalf("want empty page with TotalCount=7, got len=%d total=%d", len(out.Items), total)
	}
	if out.HasNext || out.HasPrev {
		t.Fatalf("want HasNext=false HasPrev=false, got %v %v", out.HasNext, out.HasPrev)
	}
}

func TestAdminUser_List_FirstAtCap(t *testing.T) {
	t.Parallel()

	users := &mockAdminUserRepository{}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _, _, _ := buildAdminUC(users, nil, nil, authChk)

	if _, err := uc.List(adminCallerCtx("admin-1"), intPtr(maxPageSize), nil, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if users.lastListFirst != maxPageSize+1 {
		t.Fatalf("want repo first=%d, got %d", maxPageSize+1, users.lastListFirst)
	}
}

func TestAdminUser_List_AfterWithoutFirst(t *testing.T) {
	t.Parallel()

	users := &mockAdminUserRepository{}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _, _, _ := buildAdminUC(users, nil, nil, authChk)

	after := idCursor("u-a")
	_, err := uc.List(adminCallerCtx("admin-1"), nil, after, nil)
	assertValidationError(t, err, "after", "after requires first")
	if users.listCalls != 0 {
		t.Fatalf("expected no repo call on after-without-first, got %d", users.listCalls)
	}
}

func TestAdminUser_Get_Found(t *testing.T) {
	t.Parallel()

	want := &domain.User{ID: "u-target"}
	users := &mockAdminUserRepository{users: map[string]*domain.User{"u-target": want}}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _, _, _ := buildAdminUC(users, nil, nil, authChk)

	got, err := uc.Get(adminCallerCtx("admin-1"), "u-target")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != want {
		t.Fatalf("got = %p, want %p", got, want)
	}
}

func TestAdminUser_Get_Missing(t *testing.T) {
	t.Parallel()

	users := &mockAdminUserRepository{users: map[string]*domain.User{}}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _, _, _ := buildAdminUC(users, nil, nil, authChk)

	got, err := uc.Get(adminCallerCtx("admin-1"), "missing")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil user, got %+v", got)
	}
}

func TestAdminUser_EditUser_BlockedVerdictsPerformNoWrite(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name          string
		target        string
		roleIDs       []string
		wantOwnBlock  bool
		wantForbidden bool
	}{
		{name: "CannotRevokeOwnAdmin", target: "admin-1", roleIDs: []string{"r-general"}, wantOwnBlock: true},
		{name: "unknown role on self edit", target: "admin-1", roleIDs: []string{"r-admin", "r-unknown"}},
		{name: "unknown role on other-user edit", target: "target", roleIDs: []string{"r-general", "r-unknown"}},
		{name: "last admin", target: "target", roleIDs: []string{"r-general"}, wantForbidden: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			users := &mockAdminUserRepository{users: map[string]*domain.User{tc.target: {ID: domain.UserID(tc.target)}}}
			roles := &mockAdminRoleRepository{roles: map[string]*domain.Role{
				"r-admin":   {ID: "r-admin", Name: domain.AdminRoleName},
				"r-general": {ID: "r-general", Name: domain.GeneralRoleName},
			}}
			userRoles := &mockAdminUserRoleRepository{
				hasRoleByUser: map[string]bool{"target": true},
				adminCount:    1,
			}
			authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
			uc, _, _, _ := buildAdminUC(users, roles, userRoles, authChk)

			outcome, err := uc.EditUser(adminCallerCtx("admin-1"), tc.target, AdminEditUserInput{RoleIDs: tc.roleIDs})
			if users.updateTxCalls != 0 || userRoles.setCalls != 0 {
				t.Errorf("UpdateTxVersioned calls = %d, SetUserRolesTx calls = %d, want zero for both", users.updateTxCalls, userRoles.setCalls)
			}
			if tc.wantForbidden {
				assertForbidden(t, err, "cannot remove the admin role from the last admin account")
				return
			}
			if err != nil {
				t.Fatalf("EditUser: %v", err)
			}
			assertAdminEditUserOutcomeXOR(t, outcome)
			if tc.wantOwnBlock {
				if !outcome.CannotRevokeOwnAdmin {
					t.Fatalf("expected CannotRevokeOwnAdmin, got %+v", outcome)
				}
				return
			}
			want := InputValidationInfo{Field: "roleIds", Message: "role not found"}
			if outcome.Validation == nil || *outcome.Validation != want {
				t.Fatalf("Validation = %+v, want %+v", outcome.Validation, want)
			}
		})
	}
}

// PostgreSQL resolves these UUID spellings to the same user.
func TestAdminUser_EditUser_CannotRevokeOwnAdmin_DifferentlySpelledOwnID(t *testing.T) {
	t.Parallel()

	const selfUUID = "0190a3c4-7d2e-7b1a-9c3f-4e5d6a7b8c9d"
	for _, spelling := range []string{
		strings.ToUpper(selfUUID),
		"0190-a3c4-7d2e-7b1a-9c3f-4e5d-6a7b-8c9d",
		"{0190a3c47d2e7b1a9c3f4e5d6a7b8c9d}",
	} {
		t.Run(spelling, func(t *testing.T) {
			t.Parallel()
			users := &mockAdminUserRepository{users: map[string]*domain.User{selfUUID: {ID: selfUUID}}}
			roles := &mockAdminRoleRepository{
				roles: map[string]*domain.Role{
					"r-general": {ID: "r-general", Name: "general"},
				},
			}
			userRoles := &mockAdminUserRoleRepository{}
			authChk := &adminAuthChecker{admins: map[string]bool{selfUUID: true}}
			uc, _, _, _ := buildAdminUC(users, roles, userRoles, authChk)

			outcome, err := uc.EditUser(adminCallerCtx(selfUUID), spelling, AdminEditUserInput{
				RoleIDs: []string{"r-general"},
			})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			assertAdminEditUserOutcomeXOR(t, outcome)
			if !outcome.CannotRevokeOwnAdmin {
				t.Fatalf("CannotRevokeOwnAdmin = false, want true")
			}
			if userRoles.setCalls != 0 {
				t.Fatalf("SetUserRolesTx calls = %d, want 0", userRoles.setCalls)
			}
		})
	}
}

func TestAdminUser_EditUser_Self_UnknownRoleID_DifferentlySpelledOwnID(t *testing.T) {
	t.Parallel()

	const selfUUID = "0190a3c4-7d2e-7b1a-9c3f-4e5d6a7b8c9d"
	for _, spelling := range []string{
		strings.ToUpper(selfUUID),
		"0190-a3c4-7d2e-7b1a-9c3f-4e5d-6a7b-8c9d",
		"{0190a3c47d2e7b1a9c3f4e5d6a7b8c9d}",
	} {
		t.Run(spelling, func(t *testing.T) {
			t.Parallel()
			users := &mockAdminUserRepository{users: map[string]*domain.User{selfUUID: {ID: selfUUID}}}
			roles := &mockAdminRoleRepository{
				roles: map[string]*domain.Role{
					"r-admin": {ID: "r-admin", Name: domain.AdminRoleName},
				},
			}
			userRoles := &mockAdminUserRoleRepository{}
			authChk := &adminAuthChecker{admins: map[string]bool{selfUUID: true}}
			uc, _, _, _ := buildAdminUC(users, roles, userRoles, authChk)

			outcome, err := uc.EditUser(adminCallerCtx(selfUUID), spelling, AdminEditUserInput{
				RoleIDs: []string{"r-unknown"},
			})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			assertAdminEditUserOutcomeXOR(t, outcome)
			want := InputValidationInfo{Field: "roleIds", Message: "role not found"}
			if outcome.Validation == nil || *outcome.Validation != want {
				t.Fatalf("Validation = %+v, want %+v", outcome.Validation, want)
			}
			if outcome.CannotRevokeOwnAdmin {
				t.Fatal("CannotRevokeOwnAdmin = true, want false")
			}
			if userRoles.setCalls != 0 {
				t.Fatalf("SetUserRolesTx calls = %d, want 0", userRoles.setCalls)
			}
		})
	}
}

// PostgreSQL’s uuid_in grammar defines the accepted spellings.
func TestParsePgUUID(t *testing.T) {
	t.Parallel()

	const canonical = "0190a3c4-7d2e-7b1a-9c3f-4e5d6a7b8c9d"
	accept := []string{
		canonical,
		strings.ToUpper(canonical),
		"0190a3c47d2e7b1a9c3f4e5d6a7b8c9d",
		"{" + canonical + "}",
		"{0190a3c47d2e7b1a9c3f4e5d6a7b8c9d}",
		"0190-a3c4-7d2e-7b1a-9c3f-4e5d-6a7b-8c9d",
		"0190a3c47d2e-7b1a-9c3f-4e5d6a7b8c9d",
	}
	for _, in := range accept {
		got, ok := parsePgUUID(in)
		if !ok || got.String() != canonical {
			t.Errorf("parsePgUUID(%q) = (%v, %v), want (%s, true)", in, got, ok, canonical)
		}
	}
	reject := []string{
		"0-190a3c47d2e7b1a9c3f4e5d6a7b8c9d",
		"{0190a3c47d2e7b1a9c3f4e5d6a7b8c9d",
		"0190a3c47d2e7b1a9c3f4e5d6a7b8c9d}",
		"0190a3c4--7d2e-7b1a-9c3f-4e5d6a7b8c9d",
		"0190a3c47d2e7b1a9c3f4e5d6a7b8c9d-",
		"01-90a3c47d2e7b1a9c3f4e5d6a7b8c9d",
		"0190a3-c47d2e7b1a9c3f4e5d6a7b8c9d",
		"urn:uuid:" + canonical,
		" " + canonical,
		"0190a3c47d2e7b1a9c3f4e5d6a7b8c9",
		"0190a3c47d2e7b1a9c3f4e5d6a7b8c9d0",
		"g190a3c47d2e7b1a9c3f4e5d6a7b8c9d",
		"",
	}
	for _, in := range reject {
		if got, ok := parsePgUUID(in); ok {
			t.Errorf("parsePgUUID(%q) = (%v, true), want rejection", in, got)
		}
	}
}

func TestNormalizeAdminEditRoleIDs_CanonicalisesUUIDs(t *testing.T) {
	t.Parallel()

	const upper = "0190A3C4-7D2E-7B1A-9C3F-4E5D6A7B8C9D"
	const lower = "0190a3c4-7d2e-7b1a-9c3f-4e5d6a7b8c9d"
	tests := []struct {
		name    string
		in      []string
		want    []string
		wantErr *InputValidationInfo
	}{
		{name: "two spellings of one uuid are duplicates", in: []string{upper, lower}, wantErr: &InputValidationInfo{Field: "roleIds", Message: "role IDs must be unique"}},
		{name: "a re-spelling after the canonical form is a duplicate", in: []string{lower, upper}, wantErr: &InputValidationInfo{Field: "roleIds", Message: "role IDs must be unique"}},
		{name: "a postgres-only re-spelling after the canonical form is a duplicate", in: []string{lower, "{0190a3c47d2e7b1a9c3f4e5d6a7b8c9d}"}, wantErr: &InputValidationInfo{Field: "roleIds", Message: "role IDs must be unique"}},
		{name: "38-char spelling without braces passes through", in: []string{"x" + lower + "y"}, want: []string{"x" + lower + "y"}},
		{name: "upper-case uuid is lower-cased", in: []string{upper}, want: []string{lower}},
		{name: "urn:uuid spelling is canonicalised", in: []string{"urn:uuid:" + upper}, want: []string{lower}},
		{name: "urn:uuid spelling duplicates its canonical form", in: []string{"urn:uuid:" + lower, lower}, wantErr: &InputValidationInfo{Field: "roleIds", Message: "role IDs must be unique"}},
		{name: "non-uuid id passes through", in: []string{"r-general"}, want: []string{"r-general"}},
		{name: "postgres-only spelling duplicates its canonical form", in: []string{"0190-a3c4-7d2e-7b1a-9c3f-4e5d-6a7b-8c9d", lower}, wantErr: &InputValidationInfo{Field: "roleIds", Message: "role IDs must be unique"}},
		{name: "postgres-only spelling is canonicalised", in: []string{"{0190a3c47d2e7b1a9c3f4e5d6a7b8c9d}"}, want: []string{lower}},
		{name: "spelling postgres rejects passes through", in: []string{"0-190a3c47d2e7b1a9c3f4e5d6a7b8c9d"}, want: []string{"0-190a3c47d2e7b1a9c3f4e5d6a7b8c9d"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, info := normalizeAdminEditRoleIDs(tt.in)
			if tt.wantErr != nil {
				if info == nil || *info != *tt.wantErr {
					t.Fatalf("validation = %+v, want %+v", info, tt.wantErr)
				}
				return
			}
			if info != nil {
				t.Fatalf("unexpected validation: %+v", info)
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("normalizeAdminEditRoleIDs(%v) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestAdminUser_List_CancelledFromAdminCheck(t *testing.T) {
	t.Parallel()

	authChk := &adminAuthChecker{err: context.Canceled}
	users := &mockAdminUserRepository{}
	uc, _, _, _ := buildAdminUC(users, nil, nil, authChk)

	_, err := uc.List(adminCallerCtx("admin-1"), nil, nil, nil)
	assertCancelled(t, err)
	if users.listCalls != 0 {
		t.Fatalf("expected no repo call after cancellation, got %d", users.listCalls)
	}
}

func TestAdminUser_List_CancelledFromRepo(t *testing.T) {
	t.Parallel()

	users := &mockAdminUserRepository{listErr: context.DeadlineExceeded}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _, _, _ := buildAdminUC(users, nil, nil, authChk)

	_, err := uc.List(adminCallerCtx("admin-1"), nil, nil, nil)
	assertCancelled(t, err)
}

func TestAdminUser_AnonymousUnauthenticated(t *testing.T) {
	t.Parallel()

	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	users := &mockAdminUserRepository{}
	uc, _, _, _ := buildAdminUC(users, nil, nil, authChk)

	_, err := uc.List(anonCtx(), nil, nil, nil)
	assertUnauthenticated(t, err)
	if authChk.calls != 0 {
		t.Fatalf("expected 0 IsAdmin calls for anonymous caller, got %d", authChk.calls)
	}
}

func TestAdminUser_IsAdminInternalError(t *testing.T) {
	t.Parallel()

	authChk := &adminAuthChecker{err: errors.New("db down")}
	users := &mockAdminUserRepository{}
	uc, _, _, _ := buildAdminUC(users, nil, nil, authChk)

	_, err := uc.List(adminCallerCtx("admin-1"), nil, nil, nil)
	assertInternalChain(t, err, "usecase: admin user: check admin")
}

func TestAdminUser_Get_RepoError_Wrapped(t *testing.T) {
	t.Parallel()

	users := &mockAdminUserRepository{findErr: errors.New("db down")}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _, _, _ := buildAdminUC(users, nil, nil, authChk)

	got, err := uc.Get(adminCallerCtx("admin-1"), "u-target")
	require.Nil(t, got)
	assertInternalChain(t, err, "usecase: admin user get")
	require.ErrorIs(t, err, users.findErr)
}

func TestAdminUser_Get_Cancelled(t *testing.T) {
	t.Parallel()

	users := &mockAdminUserRepository{findErr: context.Canceled}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _, _, _ := buildAdminUC(users, nil, nil, authChk)

	_, err := uc.Get(adminCallerCtx("admin-1"), "u-target")
	assertCancelled(t, err)
	if err != context.Canceled {
		t.Fatalf("expected unwrapped context.Canceled, got %T: %v", err, err)
	}
}

func assertAdminEditUserOutcomeXOR(t *testing.T, outcome AdminEditUserOutcome) {
	t.Helper()
	set := 0
	if outcome.User != nil {
		set++
	}
	if outcome.Validation != nil {
		set++
	}
	if outcome.CannotRevokeOwnAdmin {
		set++
	}
	if outcome.ConcurrentUpdate {
		set++
	}
	if set != 1 {
		t.Fatalf("AdminEditUserOutcome XOR: expected exactly one variant set, got %d (outcome=%+v)", set, outcome)
	}
}

func TestAdminUser_EditUser_CallerDemotedBeforeLock_Forbidden(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name        string
		targetAdmin bool
		input       AdminEditUserInput
	}{
		{"demote", true, AdminEditUserInput{RoleIDs: []string{"r-general"}}},
		{"promote", false, AdminEditUserInput{RoleIDs: []string{"r-admin"}}},
		{"profile-only", false, AdminEditUserInput{DisplayName: ptr("Alice")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			users := &mockAdminUserRepository{users: map[string]*domain.User{"target": {ID: "target"}}}
			roles := &mockAdminRoleRepository{roles: map[string]*domain.Role{
				"r-general": {ID: "r-general", Name: "general"},
				"r-admin":   {ID: "r-admin", Name: domain.AdminRoleName},
			}}
			userRoles := &mockAdminUserRoleRepository{
				hasRoleByUser: map[string]bool{"caller": false, "target": tc.targetAdmin},
				adminCount:    2,
			}
			uc, _, _, _ := buildAdminUC(users, roles, userRoles, &adminAuthChecker{admins: map[string]bool{"caller": true}})

			_, err := uc.EditUser(adminCallerCtx("caller"), "target", tc.input)
			if users.updateTxCalls != 0 || userRoles.setCalls != 0 {
				t.Errorf("update=%d set=%d, want no writes", users.updateTxCalls, userRoles.setCalls)
			}
			assertForbidden(t, err, "admin only")
			_, ok := err.(*ucerr.ForbiddenError)
			require.True(t, ok, "expected unwrapped *ucerr.ForbiddenError, got %T", err)
		})
	}
}

func TestAdminUser_DeleteUser_CallerDemotedBeforeLock_Forbidden(t *testing.T) {
	t.Parallel()
	userRoles := &mockAdminUserRoleRepository{hasRoleByUser: map[string]bool{"caller": false}}
	uc, users, _, _ := buildAdminUC(nil, nil, userRoles, &adminAuthChecker{admins: map[string]bool{"caller": true}})

	err := uc.DeleteUser(adminCallerCtx("caller"), "target")
	if users.deleteAuthCalls != 0 {
		t.Errorf("delete=%d, want no writes", users.deleteAuthCalls)
	}
	assertForbidden(t, err, "admin only")
}
