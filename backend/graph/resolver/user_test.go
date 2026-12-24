package resolver_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/transport"

	"backend/graph/generated"
	"backend/graph/resolver"
	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase"
)

type mockUserRepository struct {
	findResult    *domain.User
	findErr       error
	updateResult  *domain.User
	capturedPatch repository.UserUpdate
	deleteAuthErr error
}

func (m *mockUserRepository) FindByID(_ context.Context, _ domain.UserID) (*domain.User, error) {
	return m.findResult, m.findErr
}

func (m *mockUserRepository) Update(_ context.Context, _ domain.UserID, patch repository.UserUpdate) (*domain.User, error) {
	m.capturedPatch = patch
	return m.updateResult, nil
}

func (m *mockUserRepository) DeleteAuthUserTx(_ context.Context, _ repository.Tx, _ domain.UserID) error {
	return m.deleteAuthErr
}

func (m *mockUserRepository) AuthUserExists(_ context.Context, _ domain.UserID) (bool, error) {
	return true, nil
}

func ptr(s string) *string { return &s }

// Go does not allow taking the address of a conversion such as domain.DisplayName(s).
func dnPtr(s string) *domain.DisplayName {
	d := domain.DisplayName(s)
	return &d
}

func newServer(mock *mockUserRepository) *handler.Server {
	uc := usecase.NewUserUsecase(nil, mock, nil, newDiscardLogger())
	r := resolver.NewResolver(uc, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	srv := handler.New(generated.NewExecutableSchema(generated.Config{Resolvers: r}))
	srv.AddTransport(transport.POST{})
	return srv
}

func gqlRequest(t *testing.T, srv *handler.Server, ctx context.Context, body string) map[string]any {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/query", bytes.NewBufferString(body))
	req = req.WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	var out map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&out); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return out
}

func authedCtx(sub string) context.Context {
	return auth.ContextWithUser(context.Background(), &auth.AuthUser{Sub: sub})
}

func errCode(t *testing.T, resp map[string]any) string {
	t.Helper()
	errs, ok := resp["errors"].([]any)
	if !ok || len(errs) == 0 {
		t.Fatalf("expected errors in response, got %v", resp)
	}
	ext, _ := errs[0].(map[string]any)["extensions"].(map[string]any)
	code, _ := ext["code"].(string)
	return code
}

const meQuery = `{"query":"{ me { id displayName bio avatarUrl } }"}`

func TestResolver_Me_Authenticated(t *testing.T) {
	t.Parallel()
	mock := &mockUserRepository{
		findResult: &domain.User{ID: "u1", DisplayName: dnPtr("Alice")},
	}
	srv := newServer(mock)
	resp := gqlRequest(t, srv, authedCtx("u1"), meQuery)

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	me, _ := data["me"].(map[string]any)
	if me == nil {
		t.Fatalf("expected data.me, got nil; full response: %v", resp)
	}
	if me["id"] != "u1" {
		t.Fatalf("expected id=u1, got %v", me["id"])
	}
	if me["displayName"] != "Alice" {
		t.Fatalf("expected displayName=Alice, got %v", me["displayName"])
	}
}

// The auth.users row may exist before the handle_new_user trigger runs.
func TestResolver_Me_ProvisioningRace_EmptyUser(t *testing.T) {
	t.Parallel()
	mock := &mockUserRepository{findErr: repository.ErrNotFound}
	srv := newServer(mock)
	resp := gqlRequest(t, srv, authedCtx("u1"), meQuery)

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	me, _ := data["me"].(map[string]any)
	if me == nil {
		t.Fatalf("expected data.me, got nil; full response: %v", resp)
	}
	if me["id"] != "u1" {
		t.Fatalf("expected id=u1, got %v", me["id"])
	}
}

func updateProfileMutation(displayName string, bio *string) string {
	type vars struct {
		Input struct {
			DisplayName string  `json:"displayName"`
			Bio         *string `json:"bio,omitempty"`
		} `json:"input"`
	}
	v := vars{}
	v.Input.DisplayName = displayName
	v.Input.Bio = bio

	b, _ := json.Marshal(map[string]any{
		"query": `mutation($input: UpdateProfileInput!) {
			updateProfile(input: $input) {
				__typename
				... on UpdateProfileSuccess { user { id displayName bio } }
				... on InputValidationError { field message }
			}
		}`,
		"variables": v,
	})
	return string(b)
}

func TestResolver_UpdateProfile_BioVariants(t *testing.T) {
	t.Parallel()

	returned := &domain.User{ID: "u1", DisplayName: dnPtr("Alice")}

	cases := []struct {
		name          string
		bio           *string
		checkBioIsNil bool
		wantBio       *string
	}{
		{
			name:          "bio==nil leaves patch.Bio nil",
			bio:           nil,
			checkBioIsNil: true,
		},
		{
			name:    "bio==&\"\" explicit clear passes through",
			bio:     ptr(""),
			wantBio: ptr(""),
		},
		{
			name:    "bio==&\"hello\" passes through",
			bio:     ptr("hello"),
			wantBio: ptr("hello"),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			mock := &mockUserRepository{updateResult: returned}
			srv := newServer(mock)

			body := updateProfileMutation("Alice", tc.bio)
			resp := gqlRequest(t, srv, authedCtx("u1"), body)

			if _, hasErrs := resp["errors"]; hasErrs {
				t.Fatalf("unexpected errors: %v", resp["errors"])
			}

			data, _ := resp["data"].(map[string]any)
			payload, _ := data["updateProfile"].(map[string]any)
			if payload == nil {
				t.Fatalf("expected data.updateProfile, got nil; response: %v", resp)
			}
			if payload["__typename"] != "UpdateProfileSuccess" {
				t.Fatalf("expected __typename=UpdateProfileSuccess, got %v", payload["__typename"])
			}

			if tc.checkBioIsNil {
				if mock.capturedPatch.Bio.Ptr() != nil {
					t.Fatalf("expected patch.Bio == nil, got %q", *mock.capturedPatch.Bio.Ptr())
				}
			} else if tc.wantBio != nil {
				if mock.capturedPatch.Bio.Ptr() == nil {
					t.Fatalf("expected patch.Bio == %q, got nil", *tc.wantBio)
				}
				if *mock.capturedPatch.Bio.Ptr() != *tc.wantBio {
					t.Fatalf("expected patch.Bio=%q, got %q", *tc.wantBio, *mock.capturedPatch.Bio.Ptr())
				}
			}
		})
	}
}

func TestResolver_UpdateProfile_HappyPath(t *testing.T) {
	t.Parallel()

	returned := &domain.User{ID: "u1", DisplayName: dnPtr("Alice")}
	mock := &mockUserRepository{updateResult: returned}
	srv := newServer(mock)

	resp := gqlRequest(t, srv, authedCtx("u1"), updateProfileMutation("Alice", nil))

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	payload, _ := data["updateProfile"].(map[string]any)
	if payload == nil {
		t.Fatalf("expected data.updateProfile, got nil; response: %v", resp)
	}
	if payload["__typename"] != "UpdateProfileSuccess" {
		t.Fatalf("expected __typename=UpdateProfileSuccess, got %v", payload["__typename"])
	}
	user, _ := payload["user"].(map[string]any)
	if user == nil {
		t.Fatalf("expected user in success payload, got nil; response: %v", resp)
	}
	if user["id"] != "u1" {
		t.Fatalf("expected user.id=u1, got %v", user["id"])
	}
}

func TestResolver_UpdateProfile_InputValidation(t *testing.T) {
	t.Parallel()

	mock := &mockUserRepository{}
	srv := newServer(mock)

	resp := gqlRequest(t, srv, authedCtx("u1"), updateProfileMutation("", nil))

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors (validation should come as data): %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	payload, _ := data["updateProfile"].(map[string]any)
	if payload == nil {
		t.Fatalf("expected data.updateProfile, got nil; response: %v", resp)
	}
	if payload["__typename"] != "InputValidationError" {
		t.Fatalf("expected __typename=InputValidationError, got %v", payload["__typename"])
	}
	if payload["field"] == nil || payload["field"] == "" {
		t.Fatalf("expected non-empty field in InputValidationError, got %v", payload["field"])
	}
}

func newDeleteMyAccountSrv(repo *mockUserRepository) *handler.Server {
	uc := usecase.NewUserUsecase(nil, repo, &mockRoleByUserIDRepo{}, newDiscardLogger())
	r := resolver.NewResolver(uc, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	srv := handler.New(generated.NewExecutableSchema(generated.Config{Resolvers: r}))
	srv.AddTransport(transport.POST{})
	return srv
}

const deleteMyAccountMutation = `{"query":"mutation { deleteMyAccount }"}`

func TestUserResolver_DeleteMyAccount_Success(t *testing.T) {
	t.Parallel()

	repo := &mockUserRepository{}
	srv := newDeleteMyAccountSrv(repo)
	resp := gqlRequest(t, srv, authedCtx("u1"), deleteMyAccountMutation)

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	if deleted, _ := data["deleteMyAccount"].(bool); !deleted {
		t.Fatalf("expected data.deleteMyAccount == true, got %v", data["deleteMyAccount"])
	}
}
