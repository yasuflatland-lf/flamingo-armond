package resolver_test

import (
	"context"
	"testing"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/transport"

	"backend/graph/generated"
	"backend/graph/resolver"
	"backend/internal/domain"
	"backend/internal/usecase"
)

type mockAdminRoleUsecase struct {
	listResult    []*domain.Role
	getResult     *domain.Role
	getErr        error
	createOutcome usecase.CreateRoleOutcome
	updateOutcome usecase.UpdateRoleOutcome
}

func (m *mockAdminRoleUsecase) List(_ context.Context) ([]*domain.Role, error) {
	return m.listResult, nil
}
func (m *mockAdminRoleUsecase) Get(_ context.Context, _ string) (*domain.Role, error) {
	return m.getResult, m.getErr
}
func (m *mockAdminRoleUsecase) Create(_ context.Context, _ string) (usecase.CreateRoleOutcome, error) {
	return m.createOutcome, nil
}
func (m *mockAdminRoleUsecase) Update(_ context.Context, _, _ string) (usecase.UpdateRoleOutcome, error) {
	return m.updateOutcome, nil
}
func (m *mockAdminRoleUsecase) Delete(_ context.Context, _ string) error {
	return nil
}

func newAdminRoleSrv(roleUC usecase.AdminRoleUsecase) *handler.Server {
	r := resolver.NewResolver(nil, nil, nil, nil, nil, nil, roleUC, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	srv := handler.New(generated.NewExecutableSchema(generated.Config{Resolvers: r}))
	srv.AddTransport(transport.POST{})
	return srv
}

const createRoleMutation = `{"query":"mutation { createRole(name: \"editor\") { __typename ... on CreateRoleSuccess { role { id name } } ... on InputValidationError { field message } } }"}`

func TestResolver_CreateRole_Success(t *testing.T) {
	t.Parallel()

	mock := &mockAdminRoleUsecase{
		createOutcome: usecase.CreateRoleOutcome{
			Role: &domain.Role{ID: "r-editor", Name: "editor"},
		},
	}
	srv := newAdminRoleSrv(mock)
	resp := gqlRequest(t, srv, authedCtx("admin"), createRoleMutation)

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	payload, _ := data["createRole"].(map[string]any)
	if payload == nil {
		t.Fatalf("expected data.createRole, got nil; response: %v", resp)
	}
	if payload["__typename"] != "CreateRoleSuccess" {
		t.Fatalf("expected __typename=CreateRoleSuccess, got %v", payload["__typename"])
	}
	role, _ := payload["role"].(map[string]any)
	if role == nil {
		t.Fatalf("expected role payload, got nil; response: %v", resp)
	}
	if role["id"] != "r-editor" {
		t.Fatalf("expected id=r-editor, got %v", role["id"])
	}
	if role["name"] != "editor" {
		t.Fatalf("expected name=editor, got %v", role["name"])
	}
}

func TestResolver_CreateRole_InputValidation_DuplicateName(t *testing.T) {
	t.Parallel()

	mock := &mockAdminRoleUsecase{
		createOutcome: usecase.CreateRoleOutcome{
			Validation: &usecase.InputValidationInfo{
				Field:   "name",
				Message: "role name already exists",
			},
		},
	}
	srv := newAdminRoleSrv(mock)
	resp := gqlRequest(t, srv, authedCtx("admin"), createRoleMutation)

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	payload, _ := data["createRole"].(map[string]any)
	if payload == nil {
		t.Fatalf("expected data.createRole, got nil; response: %v", resp)
	}
	if payload["__typename"] != "InputValidationError" {
		t.Fatalf("expected __typename=InputValidationError, got %v", payload["__typename"])
	}
	if payload["field"] != "name" {
		t.Fatalf("expected field=name, got %v", payload["field"])
	}
	if payload["message"] != "role name already exists" {
		t.Fatalf("expected message='role name already exists', got %v", payload["message"])
	}
}

const updateRoleMutation = `{"query":"mutation { updateRole(id: \"r1\", name: \"reviewer\") { __typename ... on UpdateRoleSuccess { role { id name } } ... on InputValidationError { field message } ... on CannotModifySystemRoleError { message roleId roleName } } }"}`

func TestResolver_UpdateRole_Success(t *testing.T) {
	t.Parallel()

	mock := &mockAdminRoleUsecase{
		updateOutcome: usecase.UpdateRoleOutcome{
			Role: &domain.Role{ID: "r1", Name: "reviewer"},
		},
	}
	srv := newAdminRoleSrv(mock)
	resp := gqlRequest(t, srv, authedCtx("admin"), updateRoleMutation)

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	payload, _ := data["updateRole"].(map[string]any)
	if payload == nil {
		t.Fatalf("expected data.updateRole, got nil; response: %v", resp)
	}
	if payload["__typename"] != "UpdateRoleSuccess" {
		t.Fatalf("expected __typename=UpdateRoleSuccess, got %v", payload["__typename"])
	}
	role, _ := payload["role"].(map[string]any)
	if role == nil || role["id"] != "r1" || role["name"] != "reviewer" {
		t.Fatalf("expected role={id:r1 name:reviewer}, got %v", role)
	}
}

func TestResolver_UpdateRole_SystemRoleConflict(t *testing.T) {
	t.Parallel()

	mock := &mockAdminRoleUsecase{
		updateOutcome: usecase.UpdateRoleOutcome{
			SystemRoleConflict: &usecase.SystemRoleConflictInfo{
				ID:   "r-admin",
				Name: "admin",
			},
		},
	}
	srv := newAdminRoleSrv(mock)
	resp := gqlRequest(t, srv, authedCtx("admin"), updateRoleMutation)

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	payload, _ := data["updateRole"].(map[string]any)
	if payload == nil {
		t.Fatalf("expected data.updateRole, got nil; response: %v", resp)
	}
	if payload["__typename"] != "CannotModifySystemRoleError" {
		t.Fatalf("expected __typename=CannotModifySystemRoleError, got %v", payload["__typename"])
	}
	if payload["roleId"] != "r-admin" {
		t.Fatalf("expected roleId=r-admin, got %v", payload["roleId"])
	}
	if payload["roleName"] != "admin" {
		t.Fatalf("expected roleName=admin, got %v", payload["roleName"])
	}
	msg, _ := payload["message"].(string)
	if msg == "" {
		t.Fatalf("expected non-empty message, got %q", msg)
	}
}

func TestResolver_UpdateRole_Validation(t *testing.T) {
	t.Parallel()

	const message = "role name already exists"
	mock := &mockAdminRoleUsecase{
		updateOutcome: usecase.UpdateRoleOutcome{
			Validation: &usecase.InputValidationInfo{Field: "name", Message: message},
		},
	}
	srv := newAdminRoleSrv(mock)
	resp := gqlRequest(t, srv, authedCtx("admin"), updateRoleMutation)

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	payload, _ := data["updateRole"].(map[string]any)
	if payload == nil || payload["__typename"] != "InputValidationError" {
		t.Fatalf("expected InputValidationError, got %v", payload)
	}
	if payload["field"] != "name" || payload["message"] != message {
		t.Fatalf("unexpected validation payload: %v", payload)
	}
}

const deleteRoleMutation = `{"query":"mutation { deleteRole(id: \"r-editor\") }"}`

func TestResolver_DeleteRole_Success(t *testing.T) {
	t.Parallel()

	mock := &mockAdminRoleUsecase{}
	srv := newAdminRoleSrv(mock)
	resp := gqlRequest(t, srv, authedCtx("admin"), deleteRoleMutation)

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	deleted, _ := data["deleteRole"].(bool)
	if !deleted {
		t.Fatalf("expected data.deleteRole == true, got %v", data["deleteRole"])
	}
}

func TestResolver_Role_NotFound_ReturnsNull(t *testing.T) {
	t.Parallel()

	mock := &mockAdminRoleUsecase{
		getResult: nil,
		getErr:    nil,
	}
	srv := newAdminRoleSrv(mock)
	body := `{"query":"{ role(id: \"missing-id\") { id name } }"}`
	resp := gqlRequest(t, srv, authedCtx("admin"), body)

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("expected no errors for missing role, got %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	if data == nil {
		t.Fatalf("expected data field, got nil; response: %v", resp)
	}
	if _, exists := data["role"]; !exists {
		t.Fatalf("expected data.role key (null), got absent; response: %v", resp)
	}
	if data["role"] != nil {
		t.Fatalf("expected data.role == null, got %v", data["role"])
	}
}

const rolesQuery = `{"query":"{ roles { id name } }"}`

func TestResolver_Roles_HappyPath(t *testing.T) {
	t.Parallel()

	mock := &mockAdminRoleUsecase{
		listResult: []*domain.Role{
			{ID: "r-admin", Name: "admin"},
			{ID: "r-general", Name: "general"},
		},
	}
	srv := newAdminRoleSrv(mock)
	resp := gqlRequest(t, srv, authedCtx("admin"), rolesQuery)

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	roles, _ := data["roles"].([]any)
	if len(roles) != 2 {
		t.Fatalf("expected 2 roles, got %d; response: %v", len(roles), resp)
	}
	first, _ := roles[0].(map[string]any)
	if first["id"] != "r-admin" || first["name"] != "admin" {
		t.Fatalf("roles[0] = %v, want {id:r-admin name:admin}", first)
	}
	second, _ := roles[1].(map[string]any)
	if second["id"] != "r-general" || second["name"] != "general" {
		t.Fatalf("roles[1] = %v, want {id:r-general name:general}", second)
	}
}
