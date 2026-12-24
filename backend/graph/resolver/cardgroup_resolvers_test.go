package resolver_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/transport"

	"github.com/stretchr/testify/require"

	"backend/graph/generated"
	"backend/graph/resolver"
	"backend/internal/cursor"
	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase"
)

// The usecase package does not export its mock.

type mockCardgroupRepoForResolver struct {
	findByIDResult *domain.Cardgroup
	findByIDErr    error

	findPageResult []*domain.Cardgroup
	findPageTotal  int64
	countResult    int64
	countErr       error

	updateCalled bool
	updateResult *domain.Cardgroup
	updateErr    error
}

func (m *mockCardgroupRepoForResolver) FindByID(_ context.Context, _ domain.CardgroupID) (*domain.Cardgroup, error) {
	return m.findByIDResult, m.findByIDErr
}

func (m *mockCardgroupRepoForResolver) FindPageByOwner(
	_ context.Context,
	_ domain.UserID,
	_ *repository.CardgroupCursor,
	_ int,
	_ *string,
) ([]*domain.Cardgroup, error) {
	return m.findPageResult, nil
}

func (m *mockCardgroupRepoForResolver) CountByOwnerMatching(ctx context.Context, ownerID domain.UserID, search *string) (int64, error) {
	return m.findPageTotal, nil
}

func (m *mockCardgroupRepoForResolver) CountByOwnerTx(_ context.Context, _ repository.Tx, _ domain.UserID) (int64, error) {
	return m.countResult, m.countErr
}

func (m *mockCardgroupRepoForResolver) CreateTx(_ context.Context, _ repository.Tx, _ *domain.Cardgroup) error {
	return nil
}

func (m *mockCardgroupRepoForResolver) AcquireUserCardgroupLockTx(_ context.Context, _ repository.Tx, _ domain.UserID) error {
	return nil
}

func (m *mockCardgroupRepoForResolver) Update(_ context.Context, _ domain.CardgroupID, _ repository.CardgroupUpdate) (*domain.Cardgroup, error) {
	m.updateCalled = true
	return m.updateResult, m.updateErr
}

func (m *mockCardgroupRepoForResolver) Delete(_ context.Context, _ domain.CardgroupID) error {
	return nil
}

type stubAdminRoleTxReaderForResolver struct {
	isAdmin bool
}

func (s stubAdminRoleTxReaderForResolver) HasRoleTx(_ context.Context, _ repository.Tx, _ domain.UserID, _ domain.RoleName) (bool, error) {
	return s.isAdmin, nil
}

func newCardgroupSrv(repo usecase.CardgroupRepository) *handler.Server {
	return newCardgroupSrvWithAdmin(repo, stubAdminRoleTxReaderForResolver{isAdmin: true})
}

func newCardgroupSrvWithAdmin(repo usecase.CardgroupRepository, roles usecase.AdminRoleTxReader) *handler.Server {
	cgUC := usecase.NewCardgroupUsecase(nil, repo, roles)
	r := resolver.NewResolver(nil, cgUC, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	srv := handler.New(generated.NewExecutableSchema(generated.Config{Resolvers: r}))
	srv.AddTransport(transport.POST{})
	return srv
}

const myCardgroupsConnectionQuery = `{"query":"{ myCardgroupsConnection(first: 2) { totalCount edges { cursor node { id name } } pageInfo { hasNextPage hasPreviousPage startCursor endCursor } } }"}`

func TestResolver_MyCardgroupsConnection_Authenticated_DelegatesToUsecase(t *testing.T) {
	t.Parallel()

	cgs := []*domain.Cardgroup{
		{ID: domain.CardgroupID("cg1"), OwnerID: "u1", Name: "Alpha"},
		{ID: domain.CardgroupID("cg2"), OwnerID: "u1", Name: "Beta"},
		{ID: domain.CardgroupID("cg3"), OwnerID: "u1", Name: "Gamma"},
	}
	repo := &mockCardgroupRepoForResolver{
		findPageResult: cgs,
		findPageTotal:  3,
	}
	srv := newCardgroupSrv(repo)
	resp := gqlRequest(t, srv, authedCtx("u1"), myCardgroupsConnectionQuery)

	if errs, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", errs)
	}
	data, _ := resp["data"].(map[string]any)
	conn, _ := data["myCardgroupsConnection"].(map[string]any)
	if conn == nil {
		t.Fatalf("expected data.myCardgroupsConnection, got nil; response: %v", resp)
	}

	totalCount, _ := conn["totalCount"].(float64)
	if int(totalCount) != 3 {
		t.Fatalf("expected totalCount=3, got %v", totalCount)
	}
	edges, _ := conn["edges"].([]any)
	if len(edges) != 2 {
		t.Fatalf("expected 2 edges (third row trimmed), got %d", len(edges))
	}
	assertCardgroupCursor := func(label, got, wantID string) {
		t.Helper()
		p, decErr := cursor.Decode(got)
		if decErr != nil {
			t.Fatalf("%s = %q is not a decodable cursor: %v", label, got, decErr)
		}
		want := cursor.Payload{
			ID:          wantID,
			HasOrdering: true,
			OrderBy:     "updated_at",
			Direction:   string(repository.SortDesc),
			OrderKey:    time.Time{}.UTC().Format(time.RFC3339Nano),
		}
		if p != want {
			t.Fatalf("%s decoded to %+v, want %+v", label, p, want)
		}
	}

	first, _ := edges[0].(map[string]any)
	gotFirstCursor, _ := first["cursor"].(string)
	assertCardgroupCursor("edges[0].cursor", gotFirstCursor, "cg1")
	node, _ := first["node"].(map[string]any)
	if node["name"] != "Alpha" {
		t.Fatalf("expected first node.name=Alpha, got %v", node["name"])
	}

	pageInfo, _ := conn["pageInfo"].(map[string]any)
	if pageInfo["hasNextPage"] != true {
		t.Fatalf("expected hasNextPage=true (overflow row), got %v", pageInfo["hasNextPage"])
	}
	if pageInfo["hasPreviousPage"] != false {
		t.Fatalf("expected hasPreviousPage=false on page 1, got %v", pageInfo["hasPreviousPage"])
	}
	gotStart, _ := pageInfo["startCursor"].(string)
	assertCardgroupCursor("pageInfo.startCursor", gotStart, "cg1")
	gotEnd, _ := pageInfo["endCursor"].(string)
	assertCardgroupCursor("pageInfo.endCursor", gotEnd, "cg2")
	if gotStart != gotFirstCursor {
		t.Fatalf("pageInfo.startCursor %q must be byte-identical to edges[0].cursor %q", gotStart, gotFirstCursor)
	}
}

const cardgroupByIDQuery = `{"query":"{ cardgroup(id: \"` + testCardgroupID + `\") { id name } }"}`

// Callers must not be able to tell whether another user's cardgroup exists.
func TestResolver_Cardgroup_ForeignOwned_IdenticalToNotFound(t *testing.T) {
	t.Parallel()

	foreignRepo := &mockCardgroupRepoForResolver{
		findByIDResult: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u-other", Name: "Not yours"},
	}
	foreignResp := gqlRequest(t, newCardgroupSrv(foreignRepo), authedCtx("u1"), cardgroupByIDQuery)

	missingRepo := &mockCardgroupRepoForResolver{findByIDErr: repository.ErrNotFound}
	missingResp := gqlRequest(t, newCardgroupSrv(missingRepo), authedCtx("u1"), cardgroupByIDQuery)

	for name, resp := range map[string]map[string]any{"foreign-owned": foreignResp, "non-existent": missingResp} {
		if errs, hasErrs := resp["errors"]; hasErrs {
			t.Fatalf("%s: expected no top-level error, got: %v", name, errs)
		}
		data, _ := resp["data"].(map[string]any)
		cgVal, exists := data["cardgroup"]
		if !exists {
			t.Fatalf("%s: expected data.cardgroup key present (as null), resp=%v", name, resp)
		}
		if cgVal != nil {
			t.Fatalf("%s: expected data.cardgroup == null, got %v", name, cgVal)
		}
	}

	// json.Marshal sorts map keys, making the byte comparison deterministic.
	foreignJSON, _ := json.Marshal(foreignResp)
	missingJSON, _ := json.Marshal(missingResp)
	if string(foreignJSON) != string(missingJSON) {
		t.Fatalf("existence oracle: foreign-owned %s differs from non-existent %s", foreignJSON, missingJSON)
	}
}

func TestResolver_MyCardgroupsConnection_Empty_ReturnsEmptyEdges(t *testing.T) {
	t.Parallel()

	repo := &mockCardgroupRepoForResolver{
		findPageResult: []*domain.Cardgroup{},
		findPageTotal:  0,
	}
	srv := newCardgroupSrv(repo)
	resp := gqlRequest(t, srv, authedCtx("u1"), myCardgroupsConnectionQuery)

	if errs, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", errs)
	}
	data, _ := resp["data"].(map[string]any)
	conn, _ := data["myCardgroupsConnection"].(map[string]any)
	if conn == nil {
		t.Fatalf("expected data.myCardgroupsConnection, got nil")
	}
	totalCount, _ := conn["totalCount"].(float64)
	if int(totalCount) != 0 {
		t.Fatalf("expected totalCount=0, got %v", totalCount)
	}
	edges, _ := conn["edges"].([]any)
	if len(edges) != 0 {
		t.Fatalf("expected 0 edges, got %d", len(edges))
	}
	pageInfo, _ := conn["pageInfo"].(map[string]any)
	if pageInfo["startCursor"] != nil {
		t.Fatalf("expected startCursor=nil for empty connection, got %v", pageInfo["startCursor"])
	}
	if pageInfo["endCursor"] != nil {
		t.Fatalf("expected endCursor=nil for empty connection, got %v", pageInfo["endCursor"])
	}
}

func createCardgroupBody(name string) string {
	return `{"query":"mutation { createCardgroup(input: {name: \"` + name + `\"}) { __typename ... on CreateCardgroupSuccess { cardgroup { id name } } ... on InputValidationError { field message } } }"}`
}

func TestResolver_CreateCardgroup_HappyPath(t *testing.T) {
	t.Parallel()

	repo := &mockCardgroupRepoForResolver{}
	srv := newCardgroupSrv(repo)
	resp := gqlRequest(t, srv, authedCtx("u1"), createCardgroupBody("Test Group"))

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	payload, _ := data["createCardgroup"].(map[string]any)
	if payload == nil {
		t.Fatalf("expected data.createCardgroup, got nil; response: %v", resp)
	}
	if payload["__typename"] != "CreateCardgroupSuccess" {
		t.Fatalf("expected CreateCardgroupSuccess, got %v; response: %v", payload["__typename"], resp)
	}
	cg, _ := payload["cardgroup"].(map[string]any)
	if cg == nil {
		t.Fatalf("expected cardgroup in success payload, got nil; response: %v", resp)
	}
	if cg["name"] != "Test Group" {
		t.Fatalf("expected cardgroup.name=Test Group, got %v", cg["name"])
	}
}

func TestResolver_CreateCardgroup_ValidationError_EmptyName(t *testing.T) {
	t.Parallel()

	repo := &mockCardgroupRepoForResolver{}
	srv := newCardgroupSrv(repo)
	resp := gqlRequest(t, srv, authedCtx("u1"), createCardgroupBody(""))

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors (validation should come as data): %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	payload, _ := data["createCardgroup"].(map[string]any)
	if payload == nil {
		t.Fatalf("expected data.createCardgroup, got nil; response: %v", resp)
	}
	if payload["__typename"] != "InputValidationError" {
		t.Fatalf("expected InputValidationError, got %v; response: %v", payload["__typename"], resp)
	}
	if payload["field"] != "name" {
		t.Fatalf("expected field=name, got %v; response: %v", payload["field"], resp)
	}
}

func createCardgroupBodyWithLimit(name string) string {
	return `{"query":"mutation { createCardgroup(input: {name: \"` + name + `\"}) { __typename ... on CreateCardgroupSuccess { cardgroup { id name } } ... on InputValidationError { field message } ... on CardgroupLimitReachedError { message limit current } } }"}`
}

func TestResolver_CreateCardgroup_LimitReached(t *testing.T) {
	t.Parallel()

	repo := &mockCardgroupRepoForResolver{countResult: 5}
	srv := newCardgroupSrvWithAdmin(repo, stubAdminRoleTxReaderForResolver{isAdmin: false})
	resp := gqlRequest(t, srv, authedCtx("u1"), createCardgroupBodyWithLimit("Over Limit"))

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected protocol errors (limit should come as data): %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	payload, _ := data["createCardgroup"].(map[string]any)
	if payload == nil {
		t.Fatalf("expected data.createCardgroup, got nil; response: %v", resp)
	}
	if payload["__typename"] != "CardgroupLimitReachedError" {
		t.Fatalf("expected CardgroupLimitReachedError, got %v; response: %v", payload["__typename"], resp)
	}
	limit, _ := payload["limit"].(float64)
	if int(limit) != 5 {
		t.Fatalf("expected limit=5, got %v; response: %v", limit, resp)
	}
	current, _ := payload["current"].(float64)
	if int(current) != 5 {
		t.Fatalf("expected current=5, got %v; response: %v", current, resp)
	}
}

func updateCardgroupMutation(id, name string) string {
	b, _ := json.Marshal(map[string]any{
		"query": `mutation($id: ID!, $input: UpdateCardgroupInput!) {
			updateCardgroup(id: $id, input: $input) {
				__typename
				... on UpdateCardgroupSuccess { cardgroup { id name } }
				... on InputValidationError { field message }
			}
		}`,
		"variables": map[string]any{
			"id": id,
			"input": map[string]any{
				"name": name,
			},
		},
	})
	return string(b)
}

func TestResolver_UpdateCardgroup_HappyPath(t *testing.T) {
	t.Parallel()

	updatedCG := &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u-1", Name: "NewName"}
	repo := &mockCardgroupRepoForResolver{
		findByIDResult: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u-1", Name: "OldName"},
		updateResult:   updatedCG,
	}
	srv := newCardgroupSrv(repo)

	resp := gqlRequest(t, srv, authedCtx("u-1"), updateCardgroupMutation(testCardgroupID, "NewName"))

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	payload, _ := data["updateCardgroup"].(map[string]any)
	if payload == nil {
		t.Fatalf("expected data.updateCardgroup, got nil; response: %v", resp)
	}
	if payload["__typename"] != "UpdateCardgroupSuccess" {
		t.Fatalf("expected __typename=UpdateCardgroupSuccess, got %v; response: %v", payload["__typename"], resp)
	}
	cg, _ := payload["cardgroup"].(map[string]any)
	if cg == nil {
		t.Fatalf("expected cardgroup in success payload, got nil; response: %v", resp)
	}
	if cg["id"] != testCardgroupID {
		t.Fatalf("expected cardgroup.id=%s, got %v", testCardgroupID, cg["id"])
	}
	if cg["name"] != "NewName" {
		t.Fatalf("expected cardgroup.name=NewName, got %v", cg["name"])
	}
}

func TestResolver_UpdateCardgroup_NonOwner_NotFound(t *testing.T) {
	t.Parallel()
	repo := &mockCardgroupRepoForResolver{findByIDResult: &domain.Cardgroup{ID: testCardgroupID, OwnerID: "other"}}
	srv := newCardgroupSrv(repo)
	resp := gqlRequest(t, srv, authedCtx("u-1"), updateCardgroupMutation(testCardgroupID, "NewName"))

	require.NotContains(t, resp, "errors")
	require.Equal(t, map[string]any{
		"updateCardgroup": map[string]any{
			"__typename": "InputValidationError",
			"field":      "id",
			"message":    "cardgroup not found",
		},
	}, resp["data"])
	require.False(t, repo.updateCalled)
}

func TestResolver_UpdateCardgroup_InputValidation(t *testing.T) {
	t.Parallel()

	repo := &mockCardgroupRepoForResolver{
		findByIDResult: &domain.Cardgroup{ID: domain.CardgroupID(testCardgroupID), OwnerID: "u-1", Name: "OldName"},
	}
	srv := newCardgroupSrv(repo)

	resp := gqlRequest(t, srv, authedCtx("u-1"), updateCardgroupMutation(testCardgroupID, ""))

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors (validation should come as data): %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	payload, _ := data["updateCardgroup"].(map[string]any)
	if payload == nil {
		t.Fatalf("expected data.updateCardgroup, got nil; response: %v", resp)
	}
	if payload["__typename"] != "InputValidationError" {
		t.Fatalf("expected __typename=InputValidationError, got %v; response: %v", payload["__typename"], resp)
	}
	if payload["field"] == nil || payload["field"] == "" {
		t.Fatalf("expected non-empty field in InputValidationError, got %v", payload["field"])
	}
}
