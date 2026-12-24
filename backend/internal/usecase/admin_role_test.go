package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

const testAdminRoleID = "abcdef12-3456-7890-abcd-ef1234567890"

type mockAdminRoleRepoForCRUD struct {
	lastFindID domain.RoleID
	txs        []repository.Tx
	findResult *domain.Role
	findErr    error
	findCalls  int

	createErr      error
	createCalls    int
	lastCreateRole *domain.Role

	updateResult   *domain.Role
	updateErr      error
	updateCalls    int
	lastUpdateID   string
	lastUpdateName domain.RoleName

	deleteErr    error
	deleteCalls  int
	lastDeleteID string

	listResult []*domain.Role
	listErr    error
	listCalls  int
}

func (m *mockAdminRoleRepoForCRUD) FindByID(_ context.Context, id domain.RoleID) (*domain.Role, error) {
	m.lastFindID = id
	m.findCalls++
	if m.findErr != nil {
		return nil, m.findErr
	}
	return m.findResult, nil
}

func (m *mockAdminRoleRepoForCRUD) FindByIDForUpdateTx(ctx context.Context, tx repository.Tx, id domain.RoleID) (*domain.Role, error) {
	m.txs = append(m.txs, tx)
	return m.FindByID(ctx, id)
}

func (m *mockAdminRoleRepoForCRUD) CreateTx(_ context.Context, tx repository.Tx, role *domain.Role) error {
	m.txs = append(m.txs, tx)
	m.createCalls++
	m.lastCreateRole = role
	return m.createErr
}

func (m *mockAdminRoleRepoForCRUD) UpdateTx(_ context.Context, tx repository.Tx, id domain.RoleID, name domain.RoleName) (*domain.Role, error) {
	m.txs = append(m.txs, tx)
	m.updateCalls++
	m.lastUpdateID = string(id)
	m.lastUpdateName = name
	if m.updateErr != nil {
		return nil, m.updateErr
	}
	if m.updateResult != nil {
		return m.updateResult, nil
	}
	return &domain.Role{ID: id, Name: name}, nil
}

func (m *mockAdminRoleRepoForCRUD) DeleteTx(_ context.Context, tx repository.Tx, id domain.RoleID) error {
	m.txs = append(m.txs, tx)
	m.deleteCalls++
	m.lastDeleteID = string(id)
	return m.deleteErr
}

func (m *mockAdminRoleRepoForCRUD) ListAll(_ context.Context) ([]*domain.Role, error) {
	m.listCalls++
	if m.listErr != nil {
		return nil, m.listErr
	}
	return m.listResult, nil
}

func buildAdminRoleUC(
	roles *mockAdminRoleRepoForCRUD,
	authChk AdminChecker,
) (AdminRoleUsecase, *mockAdminRoleRepoForCRUD) {
	if roles == nil {
		roles = &mockAdminRoleRepoForCRUD{}
	}
	if authChk == nil {
		authChk = &adminAuthChecker{}
	}
	return NewAdminRole(nil, roles, NewAdminGate(authChk, testAdminReader{authChk})), roles
}

func TestAdminRole_NonAdminForbidden(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		call func(uc AdminRoleUsecase) error
	}{
		{
			name: "List",
			call: func(uc AdminRoleUsecase) error {
				_, err := uc.List(authedCtx("u1"))
				return err
			},
		},
		{
			name: "Get",
			call: func(uc AdminRoleUsecase) error {
				_, err := uc.Get(authedCtx("u1"), testAdminRoleID)
				return err
			},
		},
		{
			name: "Create",
			call: func(uc AdminRoleUsecase) error {
				_, err := uc.Create(authedCtx("u1"), "moderator")
				return err
			},
		},
		{
			name: "Update",
			call: func(uc AdminRoleUsecase) error {
				_, err := uc.Update(authedCtx("u1"), testAdminRoleID, "moderator")
				return err
			},
		},
		{
			name: "Delete",
			call: func(uc AdminRoleUsecase) error {
				return uc.Delete(authedCtx("u1"), testAdminRoleID)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			authChk := &adminAuthChecker{admins: map[string]bool{}}
			roles := &mockAdminRoleRepoForCRUD{}
			uc, _ := buildAdminRoleUC(roles, authChk)

			err := tc.call(uc)
			assertForbidden(t, err, "admin only")

			total := roles.findCalls + roles.createCalls + roles.updateCalls +
				roles.deleteCalls + roles.listCalls
			if total != 0 {
				t.Fatalf("expected no repo calls, got find=%d create=%d update=%d delete=%d list=%d",
					roles.findCalls, roles.createCalls, roles.updateCalls,
					roles.deleteCalls, roles.listCalls)
			}
		})
	}
}

func TestAdminRole_Unauthenticated(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		call func(uc AdminRoleUsecase) error
	}{
		{
			name: "List",
			call: func(uc AdminRoleUsecase) error {
				_, err := uc.List(anonCtx())
				return err
			},
		},
		{
			name: "Get",
			call: func(uc AdminRoleUsecase) error {
				_, err := uc.Get(anonCtx(), testAdminRoleID)
				return err
			},
		},
		{
			name: "Create",
			call: func(uc AdminRoleUsecase) error {
				_, err := uc.Create(anonCtx(), "moderator")
				return err
			},
		},
		{
			name: "Update",
			call: func(uc AdminRoleUsecase) error {
				_, err := uc.Update(anonCtx(), testAdminRoleID, "moderator")
				return err
			},
		},
		{
			name: "Delete",
			call: func(uc AdminRoleUsecase) error {
				return uc.Delete(anonCtx(), testAdminRoleID)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
			roles := &mockAdminRoleRepoForCRUD{}
			uc, _ := buildAdminRoleUC(roles, authChk)

			err := tc.call(uc)
			assertUnauthenticated(t, err)
			if authChk.calls != 0 {
				t.Fatalf("expected 0 IsAdmin calls for anonymous caller, got %d", authChk.calls)
			}
		})
	}
}

func TestAdminRole_Create_Success(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	outcome, err := uc.Create(authedCtx("admin-1"), "Moderator")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertCreateRoleOutcomeXOR(t, outcome)
	if outcome.Role == nil || outcome.Role.Name != "moderator" {
		t.Fatalf("outcome.Role = %+v, want role with name=moderator", outcome.Role)
	}
	if roles.lastCreateRole.Name != "moderator" {
		t.Fatalf("repo create arg = %q, want %q (normalised)", roles.lastCreateRole.Name, "moderator")
	}
}

func TestAdminRole_Create_PassesDomainMintedID(t *testing.T) {
	t.Parallel()
	uc, roles := buildAdminRoleUC(nil, &adminAuthChecker{admins: map[string]bool{"admin-1": true}})
	outcome, err := uc.Create(authedCtx("admin-1"), "editor")
	require.NoError(t, err)
	require.NotNil(t, roles.lastCreateRole)
	require.NotEmpty(t, roles.lastCreateRole.ID)
	require.Same(t, roles.lastCreateRole, outcome.Role)
}

func TestAdminRole_Create_Validation_DuplicateName(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{createErr: repository.ErrRoleDuplicate}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	outcome, err := uc.Create(authedCtx("admin-1"), "moderator")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertCreateRoleOutcomeXOR(t, outcome)
	if outcome.Validation == nil || outcome.Validation.Field != "name" {
		t.Fatalf("outcome.Validation = %+v, want field=name", outcome.Validation)
	}
}

func TestAdminRole_Create_ContextCanceled(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{createErr: context.Canceled}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	outcome, err := uc.Create(authedCtx("admin-1"), "moderator")
	assertCancelled(t, err)
	if outcome.Role != nil || outcome.Validation != nil {
		t.Fatalf("expected zero-value outcome on cancellation, got %+v", outcome)
	}
}

// Without eris.Wrap, the resolver can pass the error through without INTERNAL classification.
func TestAdminRole_Create_InfraError(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{createErr: errors.New("db down")}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	outcome, err := uc.Create(authedCtx("admin-1"), "moderator")
	assertInternalChain(t, err, "usecase: admin role create")
	if outcome.Role != nil || outcome.Validation != nil {
		t.Fatalf("expected zero-value outcome on infra error, got %+v", outcome)
	}
}

func TestAdminRole_Property_NameValidationMatchesDomain(t *testing.T) {
	t.Parallel()
	names := rapid.OneOf(
		rapid.StringMatching("[a-z0-9_-]{1,50}"),
		rapid.StringMatching(" {0,3}[A-Za-z0-9_-]{1,50} {0,3}"),
		rapid.Just(""),
		rapid.Just("   "),
		rapid.StringMatching("[a-z]{51,60}"),
		rapid.StringMatching("[a-z]{0,5}[!@#. ][a-z]{1,5}"),
	)
	rapid.Check(t, func(t *rapid.T) {
		raw := names.Draw(t, "raw")
		parsed, parseErr := domain.ParseRoleName(raw)
		ctx := authedCtx("admin-1")
		createUC, createRepo := buildAdminRoleUC(nil, &adminAuthChecker{admins: map[string]bool{"admin-1": true}})
		updateUC, updateRepo := buildAdminRoleUC(&mockAdminRoleRepoForCRUD{
			findResult: &domain.Role{ID: testAdminRoleID, Name: "moderator"},
		}, &adminAuthChecker{admins: map[string]bool{"admin-1": true}})

		created, err := createUC.Create(ctx, raw)
		require.NoError(t, err)
		updated, err := updateUC.Update(ctx, testAdminRoleID, raw)
		require.NoError(t, err)
		if parseErr != nil {
			require.NotNil(t, created.Validation)
			require.Equal(t, "name", created.Validation.Field)
			require.Nil(t, created.Role)
			require.Zero(t, createRepo.createCalls)
			require.NotNil(t, updated.Validation)
			require.Equal(t, "name", updated.Validation.Field)
			require.Nil(t, updated.Role)
			require.Nil(t, updated.SystemRoleConflict)
			require.Zero(t, updateRepo.findCalls)
			require.Zero(t, updateRepo.updateCalls)
			return
		}

		require.Nil(t, created.Validation)
		require.Equal(t, 1, createRepo.createCalls)
		require.NotNil(t, createRepo.lastCreateRole)
		require.Equal(t, parsed, createRepo.lastCreateRole.Name)
		require.Nil(t, updated.Validation)
		require.Equal(t, 1, updateRepo.updateCalls)
		require.Equal(t, parsed, updateRepo.lastUpdateName)
	})
}

func testMalformedAdminRoleIDs(t *testing.T, check func(t *testing.T, uc AdminRoleUsecase, id string)) {
	t.Helper()
	for _, id := range []string{
		"{" + testAdminRoleID + "}",
		strings.ReplaceAll(testAdminRoleID, "-", ""),
		"urn:uuid:" + testAdminRoleID,
		"not-a-uuid",
	} {
		t.Run(id, func(t *testing.T) {
			caller := &callerTxStub{t: t, tx: &fakeTx{}, admin: true}
			checker := &adminAuthChecker{admins: map[string]bool{"caller": true}}
			roles := &mockAdminRoleRepoForCRUD{}
			run := func(context.Context, func(repository.Tx) error) error {
				t.Fatal("unexpected transaction")
				return nil
			}
			uc := NewAdminRole(run, roles, NewAdminGate(checker, caller))

			check(t, uc, id)

			require.Equal(t, 1, checker.calls)
			require.Empty(t, caller.calls)
			require.Zero(t, roles.findCalls+roles.createCalls+roles.updateCalls+roles.deleteCalls+roles.listCalls)
		})
	}
}

func TestAdminRole_Get_MalformedID_ReturnsNil(t *testing.T) {
	t.Parallel()
	testMalformedAdminRoleIDs(t, func(t *testing.T, uc AdminRoleUsecase, id string) {
		role, err := uc.Get(authedCtx("caller"), id)
		require.NoError(t, err)
		require.Nil(t, role)
	})
}

func TestAdminRole_Update_MalformedID_RoleNotFoundValidation(t *testing.T) {
	t.Parallel()
	testMalformedAdminRoleIDs(t, func(t *testing.T, uc AdminRoleUsecase, id string) {
		outcome, err := uc.Update(authedCtx("caller"), id, "reviewer")
		require.NoError(t, err)
		require.Equal(t, UpdateRoleOutcome{Validation: &InputValidationInfo{
			Field: "id", Message: "role not found",
		}}, outcome)
	})
}

func TestAdminRole_Update_InvalidName_ReportedBeforeMalformedID(t *testing.T) {
	t.Parallel()
	testMalformedAdminRoleIDs(t, func(t *testing.T, uc AdminRoleUsecase, id string) {
		outcome, err := uc.Update(authedCtx("caller"), id, "")
		require.NoError(t, err)
		require.Equal(t, UpdateRoleOutcome{Validation: &InputValidationInfo{
			Field: "name", Message: "name is required",
		}}, outcome)
	})
}

func TestAdminRole_Delete_MalformedID_RoleNotFound(t *testing.T) {
	t.Parallel()
	testMalformedAdminRoleIDs(t, func(t *testing.T, uc AdminRoleUsecase, id string) {
		err := uc.Delete(authedCtx("caller"), id)
		assertValidationError(t, err, "id", "role not found")
	})
}

func TestAdminRole_Update_UpperCaseID_ReachesRepositoryLowerCased(t *testing.T) {
	t.Parallel()
	roles := &mockAdminRoleRepoForCRUD{
		findResult: &domain.Role{ID: testAdminRoleID, Name: "moderator"},
	}
	uc, _ := buildAdminRoleUC(roles, &adminAuthChecker{admins: map[string]bool{"admin-1": true}})

	outcome, err := uc.Update(authedCtx("admin-1"), strings.ToUpper(testAdminRoleID), "reviewer")
	require.NoError(t, err)
	require.NotNil(t, outcome.Role)
	require.Equal(t, domain.RoleID(testAdminRoleID), roles.lastFindID)
	require.Equal(t, testAdminRoleID, roles.lastUpdateID)
}

func TestAdminRole_Update_Success(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{
		findResult:   &domain.Role{ID: testAdminRoleID, Name: "moderator"},
		updateResult: &domain.Role{ID: testAdminRoleID, Name: "reviewer"},
	}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	outcome, err := uc.Update(authedCtx("admin-1"), testAdminRoleID, "Reviewer")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if outcome.Validation != nil {
		t.Fatalf("expected Validation==nil on happy path, got %+v", outcome.Validation)
	}
	if outcome.SystemRoleConflict != nil {
		t.Fatalf("expected SystemRoleConflict==nil on happy path, got %+v",
			outcome.SystemRoleConflict)
	}
	if outcome.Role == nil || outcome.Role.Name != "reviewer" {
		t.Fatalf("outcome.Role = %+v, want role with name=reviewer", outcome.Role)
	}
	if roles.lastUpdateID != testAdminRoleID || roles.lastUpdateName != "reviewer" {
		t.Fatalf("repo update args = (%q,%q), want (%q, reviewer)",
			roles.lastUpdateID, roles.lastUpdateName, testAdminRoleID)
	}
}

func TestAdminRole_Update_RenameSystemRoleConflict(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		roleName   string
		wantSystem bool
	}{
		{name: "admin", roleName: "admin", wantSystem: true},
		{name: "general", roleName: "general", wantSystem: true},
		{name: "non-system 'general-2'", roleName: "general-2", wantSystem: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			roles := &mockAdminRoleRepoForCRUD{
				findResult: &domain.Role{ID: testAdminRoleID, Name: domain.RoleName(tc.roleName)},
			}
			authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
			uc, _ := buildAdminRoleUC(roles, authChk)

			outcome, err := uc.Update(authedCtx("admin-1"), testAdminRoleID, "renamed")
			if tc.wantSystem {
				if err != nil {
					t.Fatalf("expected nil error on system-role refusal, got %v", err)
				}
				if outcome.SystemRoleConflict == nil {
					t.Fatalf("expected SystemRoleConflict, got nil; outcome=%+v", outcome)
				}
				if outcome.SystemRoleConflict.ID != testAdminRoleID ||
					outcome.SystemRoleConflict.Name != tc.roleName {
					t.Fatalf("SystemRoleConflict = %+v, want {ID:%s Name:%s}",
						outcome.SystemRoleConflict, testAdminRoleID, tc.roleName)
				}
				if outcome.Role != nil || outcome.Validation != nil {
					t.Fatalf("expected only SystemRoleConflict on system-role refusal, got %+v", outcome)
				}
				if roles.updateCalls != 0 {
					t.Fatalf("expected 0 repo update calls on system-role guard, got %d",
						roles.updateCalls)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for non-system role: %v", err)
			}
			if outcome.Role == nil {
				t.Fatalf("expected outcome.Role for non-system role, got nil")
			}
			if outcome.SystemRoleConflict != nil {
				t.Fatalf("expected SystemRoleConflict==nil for non-system role, got %+v",
					outcome.SystemRoleConflict)
			}
			if roles.updateCalls != 1 {
				t.Fatalf("expected 1 repo update call for non-system role, got %d",
					roles.updateCalls)
			}
		})
	}
}

func TestAdminRole_Update_FindRepoError_Wrapped(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{findErr: errors.New("db down")}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	_, err := uc.Update(authedCtx("admin-1"), testAdminRoleID, "moderator")
	assertInternalChain(t, err, "usecase: admin role update: find")
	require.ErrorIs(t, err, roles.findErr)
	require.Zero(t, roles.updateCalls)
}

func TestAdminRole_Update_NotFound(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{findErr: repository.ErrRoleNotFound}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	outcome, err := uc.Update(authedCtx("admin-1"), testAdminRoleID, "moderator")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if outcome.Validation == nil || outcome.Validation.Field != "id" {
		t.Fatalf("outcome.Validation = %+v, want field=id", outcome.Validation)
	}
	if outcome.Role != nil || outcome.SystemRoleConflict != nil {
		t.Fatalf("expected only Validation, got %+v", outcome)
	}
	if roles.updateCalls != 0 {
		t.Fatalf("expected 0 repo update calls, got %d", roles.updateCalls)
	}
}

func TestAdminRole_Update_DuplicateOnRepo(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{
		findResult: &domain.Role{ID: testAdminRoleID, Name: "moderator"},
		updateErr:  repository.ErrRoleDuplicate,
	}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	outcome, err := uc.Update(authedCtx("admin-1"), testAdminRoleID, "reviewer")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if outcome.Validation == nil || outcome.Validation.Field != "name" {
		t.Fatalf("outcome.Validation = %+v, want field=name", outcome.Validation)
	}
	if outcome.Role != nil || outcome.SystemRoleConflict != nil {
		t.Fatalf("expected only Validation, got %+v", outcome)
	}
}

// Another admin can delete the role between FindByID and Update.
func TestAdminRole_Update_TOCTOUNotFound(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{
		findResult: &domain.Role{ID: testAdminRoleID, Name: "moderator"},
		updateErr:  repository.ErrRoleNotFound,
	}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	outcome, err := uc.Update(authedCtx("admin-1"), testAdminRoleID, "reviewer")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if outcome.Validation == nil || outcome.Validation.Field != "id" {
		t.Fatalf("outcome.Validation = %+v, want field=id", outcome.Validation)
	}
	if outcome.Role != nil || outcome.SystemRoleConflict != nil {
		t.Fatalf("expected only Validation, got %+v", outcome)
	}
}

func TestAdminRole_Delete_Success(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{
		findResult: &domain.Role{ID: testAdminRoleID, Name: "moderator"},
	}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	if err := uc.Delete(authedCtx("admin-1"), testAdminRoleID); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if roles.deleteCalls != 1 {
		t.Fatalf("expected 1 repo delete call, got %d", roles.deleteCalls)
	}
	if roles.lastDeleteID != testAdminRoleID {
		t.Fatalf("repo delete id = %q, want %q", roles.lastDeleteID, testAdminRoleID)
	}
}

func TestAdminRole_Delete_SystemRoleForbidden(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		roleName string
		want     string
	}{
		{name: "admin", roleName: "admin", want: "FORBIDDEN"},
		{name: "general", roleName: "general", want: "FORBIDDEN"},
		{name: "non-system 'admin-2'", roleName: "admin-2", want: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			roles := &mockAdminRoleRepoForCRUD{
				findResult: &domain.Role{ID: testAdminRoleID, Name: domain.RoleName(tc.roleName)},
			}
			authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
			uc, _ := buildAdminRoleUC(roles, authChk)

			err := uc.Delete(authedCtx("admin-1"), testAdminRoleID)
			if tc.want == "FORBIDDEN" {
				assertForbidden(t, err, fmt.Sprintf("cannot delete system role %q", tc.roleName))
				if roles.deleteCalls != 0 {
					t.Fatalf("expected 0 repo delete calls on system-role guard, got %d",
						roles.deleteCalls)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for non-system role: %v", err)
			}
			if roles.deleteCalls != 1 {
				t.Fatalf("expected 1 repo delete call for non-system role, got %d",
					roles.deleteCalls)
			}
		})
	}
}

func TestAdminRole_Delete_FindRepoError_Wrapped(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{findErr: errors.New("db down")}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	err := uc.Delete(authedCtx("admin-1"), testAdminRoleID)
	_, validation := errors.AsType[*ucerr.ValidationError](err)
	require.False(t, validation)
	assertInternalChain(t, err, "usecase: admin role delete: find")
	require.ErrorIs(t, err, roles.findErr)
	require.Zero(t, roles.deleteCalls)
}

func TestAdminRole_Delete_NotFound(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{findErr: repository.ErrRoleNotFound}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	err := uc.Delete(authedCtx("admin-1"), testAdminRoleID)
	assertValidationError(t, err, "id", "role not found")
	if roles.deleteCalls != 0 {
		t.Fatalf("expected 0 repo delete calls, got %d", roles.deleteCalls)
	}
}

// Another admin can delete the role between FindByID and Delete.
func TestAdminRole_Delete_TOCTOUNotFound(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{
		findResult: &domain.Role{ID: testAdminRoleID, Name: "moderator"},
		deleteErr:  repository.ErrRoleNotFound,
	}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	err := uc.Delete(authedCtx("admin-1"), testAdminRoleID)
	assertValidationError(t, err, "id", "role not found")
}

func TestAdminRole_Delete_RepoInternalError(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{
		findResult: &domain.Role{ID: testAdminRoleID, Name: "moderator"},
		deleteErr:  errors.New("boom: db blew up"),
	}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	err := uc.Delete(authedCtx("admin-1"), testAdminRoleID)
	assertInternalChain(t, err, "usecase: admin role delete")
}

func TestAdminRole_Update_RepoInternalError(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{
		findResult: &domain.Role{ID: testAdminRoleID, Name: "moderator"},
		updateErr:  errors.New("boom: db blew up"),
	}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	outcome, err := uc.Update(authedCtx("admin-1"), testAdminRoleID, "reviewer")

	if outcome.Role != nil || outcome.Validation != nil || outcome.SystemRoleConflict != nil {
		t.Fatalf("expected zero-value outcome, got %+v", outcome)
	}
	assertInternalChain(t, err, "usecase: admin role update")
}

func TestAdminRole_Get_RepoError_Wrapped(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{findErr: errors.New("db down")}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	got, err := uc.Get(authedCtx("admin-1"), testAdminRoleID)
	require.Nil(t, got)
	assertInternalChain(t, err, "usecase: admin role get")
	require.ErrorIs(t, err, roles.findErr)
}

func TestAdminRole_Get_NotFoundReturnsNilNil(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{findErr: repository.ErrRoleNotFound}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	got, err := uc.Get(authedCtx("admin-1"), testAdminRoleID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil role, got %+v", got)
	}
}

func TestAdminRole_Get_Found(t *testing.T) {
	t.Parallel()

	want := &domain.Role{ID: testAdminRoleID, Name: "moderator"}
	roles := &mockAdminRoleRepoForCRUD{findResult: want}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	got, err := uc.Get(authedCtx("admin-1"), testAdminRoleID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != want {
		t.Fatalf("got = %p, want %p", got, want)
	}
}

func TestAdminRole_List_RepoError_Wrapped(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{listErr: errors.New("db down")}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	_, err := uc.List(authedCtx("admin-1"))
	assertInternalChain(t, err, "usecase: admin role list")
	require.ErrorIs(t, err, roles.listErr)
}

func TestAdminRole_List_Multiple(t *testing.T) {
	t.Parallel()

	want := []*domain.Role{
		{ID: "r-admin", Name: "admin"},
		{ID: "r-general", Name: "general"},
		{ID: "r-reviewer", Name: "reviewer"},
	}
	roles := &mockAdminRoleRepoForCRUD{listResult: want}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	got, err := uc.List(authedCtx("admin-1"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("len(roles) = %d, want %d", len(got), len(want))
	}
	for i, r := range got {
		if r.ID != want[i].ID || r.Name != want[i].Name {
			t.Errorf("roles[%d] = {%q,%q}, want {%q,%q}", i, r.ID, r.Name, want[i].ID, want[i].Name)
		}
	}
}

func assertCreateRoleOutcomeXOR(t *testing.T, outcome CreateRoleOutcome) {
	t.Helper()
	set := 0
	if outcome.Role != nil {
		set++
	}
	if outcome.Validation != nil {
		set++
	}
	if set != 1 {
		t.Fatalf("CreateRoleOutcome XOR: expected exactly one variant set, got %d (outcome=%+v)", set, outcome)
	}
}

func testAdminRoleWrite(t *testing.T, admin bool, op string) {
	t.Helper()
	caller := &callerTxStub{t: t, tx: &fakeTx{}, admin: admin}
	checker := &adminAuthChecker{admins: map[string]bool{"caller": true}}
	roles := &mockAdminRoleRepoForCRUD{findResult: &domain.Role{ID: testAdminRoleID, Name: "reviewer"}}
	uc := NewAdminRole(caller.run, roles, NewAdminGate(checker, caller))
	ctx := authedCtx("caller")
	var err error
	switch op {
	case "create":
		_, err = uc.Create(ctx, "editor")
	case "update":
		_, err = uc.Update(ctx, testAdminRoleID, "editor")
	case "delete":
		err = uc.Delete(ctx, testAdminRoleID)
	default:
		t.Fatal(op)
	}
	require.Equal(t, 1, checker.calls)
	require.Equal(t, []string{"lock", "read"}, caller.calls)
	if !admin {
		assertForbidden(t, err, "admin only")
		require.Empty(t, roles.txs)
		require.Zero(t, roles.findCalls+roles.createCalls+roles.updateCalls+roles.deleteCalls)
		return
	}
	require.NoError(t, err)
	if op == "create" {
		require.Len(t, roles.txs, 1)
	} else {
		require.Len(t, roles.txs, 2)
	}
	for _, tx := range roles.txs {
		require.Same(t, caller.tx, tx)
	}
}

func TestAdminRole_Writes_UseTheGateTransaction(t *testing.T) {
	for _, op := range []string{"create", "update", "delete"} {
		t.Run(op, func(t *testing.T) { testAdminRoleWrite(t, true, op) })
	}
}

func TestAdminRole_Create_CallerDemotedBeforeLock_Forbidden(t *testing.T) {
	testAdminRoleWrite(t, false, "create")
}

func TestAdminRole_Update_CallerDemotedBeforeLock_Forbidden(t *testing.T) {
	testAdminRoleWrite(t, false, "update")
}

func TestAdminRole_Delete_CallerDemotedBeforeLock_Forbidden(t *testing.T) {
	testAdminRoleWrite(t, false, "delete")
}
