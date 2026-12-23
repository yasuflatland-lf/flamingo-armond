package resolver_test

import (
	"context"
	"testing"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"github.com/graph-gophers/dataloader/v7"

	"backend/graph/generated"
	"backend/graph/resolver"
	"backend/internal/domain"
	"backend/internal/loader"
	"backend/internal/usecase"
)

type mockLastViewedCardgroupUsecase struct {
	setOutcome      usecase.SetLastViewedCardgroupOutcome
	setCalls        int
	lastCardgroupID string
}

func (m *mockLastViewedCardgroupUsecase) Set(_ context.Context, cardgroupID string) (usecase.SetLastViewedCardgroupOutcome, error) {
	m.setCalls++
	m.lastCardgroupID = cardgroupID
	return m.setOutcome, nil
}

func newLastViewedSrv(uc usecase.LastViewedCardgroupUsecase) *handler.Server {
	r := resolver.NewResolver(nil, nil, nil, nil, nil, nil, nil, uc, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	srv := handler.New(generated.NewExecutableSchema(generated.Config{Resolvers: r}))
	srv.AddTransport(transport.POST{})
	return srv
}

func ctxWithBothLoaders(
	base context.Context,
	prefs map[string]*domain.UserPreference,
	cgs map[string]*domain.Cardgroup,
) context.Context {
	loaders := &loader.Loaders{
		UserPreference: dataloader.NewBatchedLoader(
			func(ctx context.Context, keys []string) []*dataloader.Result[*domain.UserPreference] {
				out := make([]*dataloader.Result[*domain.UserPreference], len(keys))
				for i, k := range keys {
					if pref, ok := prefs[k]; ok {
						out[i] = &dataloader.Result[*domain.UserPreference]{Data: pref}
					} else {
						out[i] = &dataloader.Result[*domain.UserPreference]{}
					}
				}
				return out
			},
		),
		Cardgroup: dataloader.NewBatchedLoader(
			func(ctx context.Context, keys []string) []*dataloader.Result[*domain.Cardgroup] {
				out := make([]*dataloader.Result[*domain.Cardgroup], len(keys))
				for i, k := range keys {
					if cg, ok := cgs[k]; ok {
						out[i] = &dataloader.Result[*domain.Cardgroup]{Data: cg}
					} else {
						out[i] = &dataloader.Result[*domain.Cardgroup]{Error: loader.ErrNotFound}
					}
				}
				return out
			},
		),
	}
	return loader.WithContext(base, loaders)
}

const setLastViewedMutation = `{"query":"mutation { setLastViewedCardgroup(cardgroupId: \"cg-1\") { __typename ... on SetLastViewedCardgroupSuccess { user { id } } ... on InputValidationError { field message } } }"}`

func TestSetLastViewedCardgroup_HappyPath(t *testing.T) {
	t.Parallel()

	mock := &mockLastViewedCardgroupUsecase{
		setOutcome: usecase.SetLastViewedCardgroupOutcome{
			User: &domain.User{ID: "u-1"},
		},
	}
	srv := newLastViewedSrv(mock)
	resp := gqlRequest(t, srv, authedCtx("u-1"), setLastViewedMutation)

	if errs, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", errs)
	}
	data, _ := resp["data"].(map[string]any)
	payload, _ := data["setLastViewedCardgroup"].(map[string]any)
	if payload == nil {
		t.Fatalf("expected data.setLastViewedCardgroup, got nil; response: %v", resp)
	}
	if payload["__typename"] != "SetLastViewedCardgroupSuccess" {
		t.Fatalf("expected __typename=SetLastViewedCardgroupSuccess, got %v", payload["__typename"])
	}
	user, _ := payload["user"].(map[string]any)
	if user == nil {
		t.Fatalf("expected user payload, got nil; response: %v", resp)
	}
	if user["id"] != "u-1" {
		t.Fatalf("expected id=u-1, got %v", user["id"])
	}
	if mock.setCalls != 1 {
		t.Fatalf("expected 1 Set call, got %d", mock.setCalls)
	}
	if mock.lastCardgroupID != "cg-1" {
		t.Fatalf("Set called with cardgroupID=%q, want %q", mock.lastCardgroupID, "cg-1")
	}
}

func TestSetLastViewedCardgroup_InputValidation(t *testing.T) {
	t.Parallel()

	mock := &mockLastViewedCardgroupUsecase{
		setOutcome: usecase.SetLastViewedCardgroupOutcome{
			Validation: &usecase.InputValidationInfo{
				Field:   "cardgroupId",
				Message: "cardgroup not found or not owned",
			},
		},
	}
	srv := newLastViewedSrv(mock)
	resp := gqlRequest(t, srv, authedCtx("u-1"), setLastViewedMutation)

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	payload, _ := data["setLastViewedCardgroup"].(map[string]any)
	if payload == nil {
		t.Fatalf("expected data.setLastViewedCardgroup, got nil; response: %v", resp)
	}
	if payload["__typename"] != "InputValidationError" {
		t.Fatalf("expected __typename=InputValidationError, got %v", payload["__typename"])
	}
	if payload["field"] != "cardgroupId" {
		t.Fatalf("expected field=cardgroupId, got %v", payload["field"])
	}
	if payload["message"] != "cardgroup not found or not owned" {
		t.Fatalf("expected message='cardgroup not found or not owned', got %v", payload["message"])
	}
}

func newMeServer(userMock *mockUserRepository) *handler.Server {
	uc := usecase.NewUserUsecase(nil, userMock, nil, newDiscardLogger())
	r := resolver.NewResolver(uc, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	srv := handler.New(generated.NewExecutableSchema(generated.Config{Resolvers: r}))
	srv.AddTransport(transport.POST{})
	return srv
}

func TestUserLastViewedCardgroup_NoPreferenceRowReturnsNull(t *testing.T) {
	t.Parallel()

	userMock := &mockUserRepository{
		findResult: &domain.User{ID: "u-1", DisplayName: dnPtr("Alice")},
	}
	srv := newMeServer(userMock)

	ctx := ctxWithBothLoaders(
		authedCtx("u-1"),
		map[string]*domain.UserPreference{},
		map[string]*domain.Cardgroup{},
	)
	body := `{"query":"{ me { id lastViewedCardgroup { id } } }"}`
	resp := gqlRequest(t, srv, ctx, body)

	if errs, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", errs)
	}
	data, _ := resp["data"].(map[string]any)
	me, _ := data["me"].(map[string]any)
	if me == nil {
		t.Fatalf("expected data.me, got nil; response: %v", resp)
	}
	if _, exists := me["lastViewedCardgroup"]; !exists {
		t.Fatalf("expected lastViewedCardgroup key (null), got absent; response: %v", resp)
	}
	if me["lastViewedCardgroup"] != nil {
		t.Fatalf("expected lastViewedCardgroup == null, got %v", me["lastViewedCardgroup"])
	}
}

func TestUserLastViewedCardgroup_NilCardgroupIDReturnsNull(t *testing.T) {
	t.Parallel()

	userMock := &mockUserRepository{
		findResult: &domain.User{ID: "u-1", DisplayName: dnPtr("Alice")},
	}
	srv := newMeServer(userMock)

	prefs := map[string]*domain.UserPreference{
		"u-1": {UserID: "u-1", LastViewedCardgroupID: nil},
	}
	ctx := ctxWithBothLoaders(authedCtx("u-1"), prefs, map[string]*domain.Cardgroup{})
	body := `{"query":"{ me { id lastViewedCardgroup { id } } }"}`
	resp := gqlRequest(t, srv, ctx, body)

	if errs, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", errs)
	}
	data, _ := resp["data"].(map[string]any)
	me, _ := data["me"].(map[string]any)
	if me == nil {
		t.Fatalf("expected data.me, got nil; response: %v", resp)
	}
	if _, exists := me["lastViewedCardgroup"]; !exists {
		t.Fatalf("expected lastViewedCardgroup key (null), got absent; response: %v", resp)
	}
	if me["lastViewedCardgroup"] != nil {
		t.Fatalf("expected lastViewedCardgroup == null when pref.LastViewedCardgroupID is nil, got %v",
			me["lastViewedCardgroup"])
	}
}

func TestUserLastViewedCardgroup_PopulatedResolvesViaDataLoader(t *testing.T) {
	t.Parallel()

	cgID := "cg-1"
	userMock := &mockUserRepository{
		findResult: &domain.User{ID: "u-1", DisplayName: dnPtr("Alice")},
	}
	srv := newMeServer(userMock)

	prefs := map[string]*domain.UserPreference{
		"u-1": {UserID: "u-1", LastViewedCardgroupID: (*domain.CardgroupID)(&cgID)},
	}
	cgs := map[string]*domain.Cardgroup{
		cgID: {ID: domain.CardgroupID(cgID), OwnerID: "u-1", Name: "My Group"},
	}
	ctx := ctxWithBothLoaders(authedCtx("u-1"), prefs, cgs)
	body := `{"query":"{ me { id lastViewedCardgroup { id name } } }"}`
	resp := gqlRequest(t, srv, ctx, body)

	if errs, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", errs)
	}
	data, _ := resp["data"].(map[string]any)
	me, _ := data["me"].(map[string]any)
	if me == nil {
		t.Fatalf("expected data.me, got nil; response: %v", resp)
	}
	cg, _ := me["lastViewedCardgroup"].(map[string]any)
	if cg == nil {
		t.Fatalf("expected lastViewedCardgroup populated, got nil; response: %v", resp)
	}
	if cg["id"] != cgID {
		t.Fatalf("expected cardgroup id=%q, got %v", cgID, cg["id"])
	}
	if cg["name"] != "My Group" {
		t.Fatalf("expected cardgroup name=%q, got %v", "My Group", cg["name"])
	}
}

func TestUserLastViewedCardgroup_DanglingIDResolvesNull(t *testing.T) {
	t.Parallel()

	cgID := "cg-deleted"
	userMock := &mockUserRepository{
		findResult: &domain.User{ID: "u-1", DisplayName: dnPtr("Alice")},
	}
	srv := newMeServer(userMock)

	prefs := map[string]*domain.UserPreference{
		"u-1": {UserID: "u-1", LastViewedCardgroupID: (*domain.CardgroupID)(&cgID)},
	}
	ctx := ctxWithBothLoaders(authedCtx("u-1"), prefs, map[string]*domain.Cardgroup{})
	body := `{"query":"{ me { id lastViewedCardgroup { id } } }"}`
	resp := gqlRequest(t, srv, ctx, body)

	if errs, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors for dangling FK: %v", errs)
	}
	data, _ := resp["data"].(map[string]any)
	me, _ := data["me"].(map[string]any)
	if me == nil {
		t.Fatalf("expected data.me, got nil; response: %v", resp)
	}
	if me["lastViewedCardgroup"] != nil {
		t.Fatalf("expected lastViewedCardgroup == null on dangling FK, got %v",
			me["lastViewedCardgroup"])
	}
}
