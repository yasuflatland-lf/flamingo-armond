package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

type mockAdminRoleRepoForCRUD struct {
	txs        []repository.Tx
	findResult *domain.Role
	findErr    error
	findCalls  int
	lastFindID string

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

func (m *mockAdminRoleRepoForCRUD) FindByID(_ context.Context, id string) (*domain.Role, error) {
	m.findCalls++
	m.lastFindID = id
	if m.findErr != nil {
		return nil, m.findErr
	}
	return m.findResult, nil
}

func (m *mockAdminRoleRepoForCRUD) FindByIDForUpdateTx(ctx context.Context, tx repository.Tx, id string) (*domain.Role, error) {
	m.txs = append(m.txs, tx)
	return m.FindByID(ctx, id)
}

func (m *mockAdminRoleRepoForCRUD) CreateTx(_ context.Context, tx repository.Tx, role *domain.Role) error {
	m.txs = append(m.txs, tx)
	m.createCalls++
	m.lastCreateRole = role
	return m.createErr
}

func (m *mockAdminRoleRepoForCRUD) UpdateTx(_ context.Context, tx repository.Tx, id string, name domain.RoleName) (*domain.Role, error) {
	m.txs = append(m.txs, tx)
	m.updateCalls++
	m.lastUpdateID = id
	m.lastUpdateName = name
	if m.updateErr != nil {
		return nil, m.updateErr
	}
	if m.updateResult != nil {
		return m.updateResult, nil
	}
	return &domain.Role{ID: id, Name: name}, nil
}

func (m *mockAdminRoleRepoForCRUD) DeleteTx(_ context.Context, tx repository.Tx, id string) error {
	m.txs = append(m.txs, tx)
	m.deleteCalls++
	m.lastDeleteID = id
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
				_, err := uc.Get(authedCtx("u1"), "any")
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
				_, err := uc.Update(authedCtx("u1"), "r-1", "moderator")
				return err
			},
		},
		{
			name: "Delete",
			call: func(uc AdminRoleUsecase) error {
				return uc.Delete(authedCtx("u1"), "r-1")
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
				_, err := uc.Get(anonCtx(), "any")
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
				_, err := uc.Update(anonCtx(), "r-1", "moderator")
				return err
			},
		},
		{
			name: "Delete",
			call: func(uc AdminRoleUsecase) error {
				return uc.Delete(anonCtx(), "r-1")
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

func TestAdminRole_Create_Validation_EmptyName(t *testing.T) {
	t.Parallel()

	cases := []string{"", "   "}
	for _, in := range cases {
		t.Run("input="+in, func(t *testing.T) {
			t.Parallel()
			roles := &mockAdminRoleRepoForCRUD{}
			authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
			uc, _ := buildAdminRoleUC(roles, authChk)

			outcome, err := uc.Create(authedCtx("admin-1"), in)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			assertCreateRoleOutcomeXOR(t, outcome)
			if outcome.Validation == nil || outcome.Validation.Field != "name" {
				t.Fatalf("outcome.Validation = %+v, want field=name", outcome.Validation)
			}
			if roles.createCalls != 0 {
				t.Fatalf("expected no repo create on validation failure, got %d", roles.createCalls)
			}
		})
	}
}

func TestAdminRole_Create_Validation_TooLong(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	overMax := strings.Repeat("a", 51)
	outcome, err := uc.Create(authedCtx("admin-1"), overMax)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertCreateRoleOutcomeXOR(t, outcome)
	if outcome.Validation == nil || outcome.Validation.Field != "name" {
		t.Fatalf("outcome.Validation = %+v, want field=name", outcome.Validation)
	}
	if roles.createCalls != 0 {
		t.Fatalf("expected no repo create on validation failure, got %d", roles.createCalls)
	}
}

func TestAdminRole_Create_Validation_InvalidChars(t *testing.T) {
	t.Parallel()

	cases := []string{
		"foo bar",
		"FOO!",
		"rôle",
		"foo.bar",
	}
	for _, in := range cases {
		t.Run("input="+in, func(t *testing.T) {
			t.Parallel()
			roles := &mockAdminRoleRepoForCRUD{}
			authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
			uc, _ := buildAdminRoleUC(roles, authChk)

			outcome, err := uc.Create(authedCtx("admin-1"), in)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			assertCreateRoleOutcomeXOR(t, outcome)
			if outcome.Validation == nil || outcome.Validation.Field != "name" {
				t.Fatalf("outcome.Validation = %+v, want field=name", outcome.Validation)
			}
			if roles.createCalls != 0 {
				t.Fatalf("expected no repo create on validation failure, got %d", roles.createCalls)
			}
		})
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

func TestAdminRole_Create_NormalizesBeforeUniqueCheck(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		input    string
		wantRepo string
	}{
		{
			name:     "mixed case",
			input:    "Admin",
			wantRepo: "admin",
		},
		{
			name:     "uppercase",
			input:    "ADMIN",
			wantRepo: "admin",
		},
		{
			name:     "trim whitespace",
			input:    "  admin  ",
			wantRepo: "admin",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			roles := &mockAdminRoleRepoForCRUD{}
			authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
			uc, _ := buildAdminRoleUC(roles, authChk)

			outcome, err := uc.Create(authedCtx("admin-1"), tc.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			assertCreateRoleOutcomeXOR(t, outcome)
			if outcome.Role == nil || outcome.Role.Name != domain.RoleName(tc.wantRepo) {
				t.Fatalf("outcome.Role = %+v, want role with name=%s", outcome.Role, tc.wantRepo)
			}
			if roles.lastCreateRole.Name != domain.RoleName(tc.wantRepo) {
				t.Fatalf("repo create arg = %q, want %q (normalised)", roles.lastCreateRole.Name, tc.wantRepo)
			}
			if roles.createCalls != 1 {
				t.Fatalf("expected 1 repo create call, got %d", roles.createCalls)
			}
		})
	}
}

func TestAdminRole_Create_Validation_DuplicateMatchesAfterNormalization(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{createErr: repository.ErrRoleDuplicate}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	outcome, err := uc.Create(authedCtx("admin-1"), "Admin")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertCreateRoleOutcomeXOR(t, outcome)
	if outcome.Validation == nil || outcome.Validation.Field != "name" {
		t.Fatalf("outcome.Validation = %+v, want field=name", outcome.Validation)
	}
	if roles.lastCreateRole.Name != "admin" {
		t.Fatalf("repo create arg = %q, want %q (normalised before duplicate check)",
			roles.lastCreateRole.Name, "admin")
	}
	if roles.createCalls != 1 {
		t.Fatalf("expected 1 repo create call, got %d", roles.createCalls)
	}
}

func TestAdminRole_Update_Success(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{
		findResult:   &domain.Role{ID: "r-1", Name: "moderator"},
		updateResult: &domain.Role{ID: "r-1", Name: "reviewer"},
	}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	outcome, err := uc.Update(authedCtx("admin-1"), "r-1", "Reviewer")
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
	if roles.lastUpdateID != "r-1" || roles.lastUpdateName != "reviewer" {
		t.Fatalf("repo update args = (%q,%q), want (r-1, reviewer)",
			roles.lastUpdateID, roles.lastUpdateName)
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
				findResult: &domain.Role{ID: "r-x", Name: domain.RoleName(tc.roleName)},
			}
			authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
			uc, _ := buildAdminRoleUC(roles, authChk)

			outcome, err := uc.Update(authedCtx("admin-1"), "r-x", "renamed")
			if tc.wantSystem {
				if err != nil {
					t.Fatalf("expected nil error on system-role refusal, got %v", err)
				}
				if outcome.SystemRoleConflict == nil {
					t.Fatalf("expected SystemRoleConflict, got nil; outcome=%+v", outcome)
				}
				if outcome.SystemRoleConflict.ID != "r-x" ||
					outcome.SystemRoleConflict.Name != tc.roleName {
					t.Fatalf("SystemRoleConflict = %+v, want {ID:r-x Name:%s}",
						outcome.SystemRoleConflict, tc.roleName)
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

	_, err := uc.Update(authedCtx("admin-1"), "r-1", "moderator")
	assertInternalChain(t, err, "usecase: admin role update: find")
	require.ErrorIs(t, err, roles.findErr)
	require.Zero(t, roles.updateCalls)
}

func TestAdminRole_Update_NotFound(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{findErr: repository.ErrRoleNotFound}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	outcome, err := uc.Update(authedCtx("admin-1"), "missing", "moderator")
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
		findResult: &domain.Role{ID: "r-1", Name: "moderator"},
		updateErr:  repository.ErrRoleDuplicate,
	}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	outcome, err := uc.Update(authedCtx("admin-1"), "r-1", "reviewer")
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

func TestAdminRole_Update_EmptyName(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	outcome, err := uc.Update(authedCtx("admin-1"), "r-1", "   ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if outcome.Validation == nil || outcome.Validation.Field != "name" {
		t.Fatalf("outcome.Validation = %+v, want field=name", outcome.Validation)
	}
	if outcome.Role != nil || outcome.SystemRoleConflict != nil {
		t.Fatalf("expected only Validation, got %+v", outcome)
	}
	if roles.findCalls != 0 || roles.updateCalls != 0 {
		t.Fatalf("expected 0 repo calls on validation failure, got find=%d update=%d",
			roles.findCalls, roles.updateCalls)
	}
}

func TestAdminRole_Update_Validation_TooLong(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	overMax := strings.Repeat("a", 51)
	outcome, err := uc.Update(authedCtx("admin-1"), "r-1", overMax)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if outcome.Validation == nil || outcome.Validation.Field != "name" {
		t.Fatalf("outcome.Validation = %+v, want field=name", outcome.Validation)
	}
	if outcome.Role != nil || outcome.SystemRoleConflict != nil {
		t.Fatalf("expected only Validation, got %+v", outcome)
	}
	if roles.findCalls != 0 || roles.updateCalls != 0 {
		t.Fatalf("expected 0 repo calls on validation failure, got find=%d update=%d",
			roles.findCalls, roles.updateCalls)
	}
}

func TestAdminRole_Update_Validation_InvalidChars(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	outcome, err := uc.Update(authedCtx("admin-1"), "r-1", "INVALID!")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if outcome.Validation == nil || outcome.Validation.Field != "name" {
		t.Fatalf("outcome.Validation = %+v, want field=name", outcome.Validation)
	}
	if outcome.Role != nil || outcome.SystemRoleConflict != nil {
		t.Fatalf("expected only Validation, got %+v", outcome)
	}
	if roles.findCalls != 0 || roles.updateCalls != 0 {
		t.Fatalf("expected 0 repo calls on validation failure, got find=%d update=%d",
			roles.findCalls, roles.updateCalls)
	}
}

// Another admin can delete the role between FindByID and Update.
func TestAdminRole_Update_TOCTOUNotFound(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{
		findResult: &domain.Role{ID: "r-1", Name: "moderator"},
		updateErr:  repository.ErrRoleNotFound,
	}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	outcome, err := uc.Update(authedCtx("admin-1"), "r-1", "reviewer")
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
		findResult: &domain.Role{ID: "r-1", Name: "moderator"},
	}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	if err := uc.Delete(authedCtx("admin-1"), "r-1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if roles.deleteCalls != 1 {
		t.Fatalf("expected 1 repo delete call, got %d", roles.deleteCalls)
	}
	if roles.lastDeleteID != "r-1" {
		t.Fatalf("repo delete id = %q, want r-1", roles.lastDeleteID)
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
				findResult: &domain.Role{ID: "r-x", Name: domain.RoleName(tc.roleName)},
			}
			authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
			uc, _ := buildAdminRoleUC(roles, authChk)

			err := uc.Delete(authedCtx("admin-1"), "r-x")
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

	err := uc.Delete(authedCtx("admin-1"), "r-1")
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

	err := uc.Delete(authedCtx("admin-1"), "missing")
	assertValidationError(t, err, "id", "role not found")
	if roles.deleteCalls != 0 {
		t.Fatalf("expected 0 repo delete calls, got %d", roles.deleteCalls)
	}
}

// Another admin can delete the role between FindByID and Delete.
func TestAdminRole_Delete_TOCTOUNotFound(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{
		findResult: &domain.Role{ID: "r-1", Name: "moderator"},
		deleteErr:  repository.ErrRoleNotFound,
	}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	err := uc.Delete(authedCtx("admin-1"), "r-1")
	assertValidationError(t, err, "id", "role not found")
}

func TestAdminRole_Delete_RepoInternalError(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{
		findResult: &domain.Role{ID: "r-1", Name: "moderator"},
		deleteErr:  errors.New("boom: db blew up"),
	}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	err := uc.Delete(authedCtx("admin-1"), "r-1")
	assertInternalChain(t, err, "usecase: admin role delete")
}

func TestAdminRole_Update_RepoInternalError(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{
		findResult: &domain.Role{ID: "r-1", Name: "moderator"},
		updateErr:  errors.New("boom: db blew up"),
	}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	outcome, err := uc.Update(authedCtx("admin-1"), "r-1", "reviewer")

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

	got, err := uc.Get(authedCtx("admin-1"), "r-1")
	require.Nil(t, got)
	assertInternalChain(t, err, "usecase: admin role get")
	require.ErrorIs(t, err, roles.findErr)
}

func TestAdminRole_Get_NotFoundReturnsNilNil(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{findErr: repository.ErrRoleNotFound}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	got, err := uc.Get(authedCtx("admin-1"), "missing")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil role, got %+v", got)
	}
}

func TestAdminRole_Get_Found(t *testing.T) {
	t.Parallel()

	want := &domain.Role{ID: "r-1", Name: "moderator"}
	roles := &mockAdminRoleRepoForCRUD{findResult: want}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	got, err := uc.Get(authedCtx("admin-1"), "r-1")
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

func TestAdminRole_List_Empty(t *testing.T) {
	t.Parallel()

	roles := &mockAdminRoleRepoForCRUD{listResult: []*domain.Role{}}
	authChk := &adminAuthChecker{admins: map[string]bool{"admin-1": true}}
	uc, _ := buildAdminRoleUC(roles, authChk)

	got, err := uc.List(authedCtx("admin-1"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got == nil {
		t.Fatal("expected non-nil empty slice, got nil")
	}
	if len(got) != 0 {
		t.Fatalf("expected 0 roles, got %d", len(got))
	}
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
	roles := &mockAdminRoleRepoForCRUD{findResult: &domain.Role{ID: "r", Name: "reviewer"}}
	uc := NewAdminRole(caller.run, roles, NewAdminGate(checker, caller))
	ctx := authedCtx("caller")
	var err error
	switch op {
	case "create":
		_, err = uc.Create(ctx, "editor")
	case "update":
		_, err = uc.Update(ctx, "r", "editor")
	case "delete":
		err = uc.Delete(ctx, "r")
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
