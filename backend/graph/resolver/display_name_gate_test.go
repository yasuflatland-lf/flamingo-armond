package resolver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/99designs/gqlgen/graphql"
	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"github.com/stretchr/testify/require"
	"github.com/vektah/gqlparser/v2/ast"

	"backend/graph/generated"
	"backend/graph/model"
	"backend/internal/gqlerr"
	"backend/internal/usecase/ucerr"
)

func TestRequiresDisplayName_ExemptSetMatchesSchema(t *testing.T) {
	schema := generated.NewExecutableSchema(generated.Config{}).Schema()
	for _, tc := range []struct {
		op     ast.Operation
		root   *ast.Definition
		exempt map[string]bool
		want   []string
	}{
		{ast.Query, schema.Query, exemptQueries, []string{"me", "health"}},
		{ast.Mutation, schema.Mutation, exemptMutations, []string{"updateProfile", "deleteMyAccount"}},
	} {
		var got []string
		for _, field := range tc.root.Fields {
			if !requiresDisplayName(tc.op, []string{field.Name}) && !strings.HasPrefix(field.Name, "__") {
				got = append(got, field.Name)
			}
		}
		require.ElementsMatch(t, tc.want, got)
		for name := range tc.exempt {
			if !strings.HasPrefix(name, "__") {
				require.NotNil(t, tc.root.Fields.ForName(name), name)
			}
		}
		require.True(t, requiresDisplayName(tc.op, []string{"futureField"}))
	}
	require.False(t, requiresDisplayName(ast.Query, []string{"__typename", "__schema", "__type"}))
	require.False(t, requiresDisplayName(ast.Mutation, []string{"__typename"}))
	require.True(t, requiresDisplayName(ast.Subscription, []string{"__typename"}))
}

type displayNameGateStub struct {
	err   error
	calls int
}

func (g *displayNameGateStub) Require(context.Context) error { g.calls++; return g.err }

type gateResolvers struct {
	generated.ResolverRoot
	generated.QueryResolver
	generated.MutationResolver
}

func (r *gateResolvers) Query() generated.QueryResolver       { return r }
func (r *gateResolvers) Mutation() generated.MutationResolver { return r }
func (r *gateResolvers) Me(context.Context) (*model.User, error) {
	return &model.User{ID: "caller"}, nil
}
func (r *gateResolvers) DeleteMyAccount(context.Context) (bool, error) { return true, nil }

func (r *gateResolvers) Users(context.Context, *int, *string, *string) (*model.UserConnection, error) {
	return &model.UserConnection{}, nil
}

func checkDisplayNameOperation(t *testing.T, query string, gateErr error, wantCalls int, wantCode gqlerr.Code) {
	t.Helper()
	gate := &displayNameGateStub{err: gateErr}
	srv := handler.New(generated.NewExecutableSchema(generated.Config{Resolvers: &gateResolvers{}}))
	srv.AddTransport(transport.POST{})
	srv.AroundOperations(DisplayNameGateMiddleware(gate))
	srv.AroundFields(func(ctx context.Context, next graphql.Resolver) (any, error) {
		if wantCode != "" {
			t.Errorf("unexpected resolver for %s", graphql.GetFieldContext(ctx).Field.Name)
		}
		return next(ctx)
	})
	body, err := json.Marshal(map[string]string{"query": query})
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/query", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, wantCalls, gate.calls)
	var resp graphql.Response
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	if wantCode == "" {
		require.Empty(t, resp.Errors)
		require.NotEqual(t, "null", string(resp.Data))
		return
	}
	require.JSONEq(t, "null", string(resp.Data))
	require.Len(t, resp.Errors, 1)
	require.Equal(t, string(wantCode), resp.Errors[0].Extensions["code"])
}

func TestDisplayNameGateMiddleware(t *testing.T) {
	for _, tc := range []struct {
		name, query string
		calls       int
		code        gqlerr.Code
	}{
		{"me", "{ me { id } }", 0, ""},
		{"delete", "mutation { deleteMyAccount }", 0, ""},
		{"alias", "{ a: myCardgroupsConnection(first: 1) { totalCount } }", 1, gqlerr.CodeDisplayNameRequired},
		{"fragment", "{ me { id } ...F } fragment F on Query { masterCatalog(first: 1) { totalCount } }", 1, gqlerr.CodeDisplayNameRequired},
		{"typename", "{ __typename }", 0, ""},
		{"skip", "{ me { id } masterCatalog(first: 1) @skip(if: true) { totalCount } }", 0, ""},
		{"include", "{ ... on Query @include(if: true) { me: masterCatalog(first: 1) { totalCount } } }", 1, gqlerr.CodeDisplayNameRequired},
		{"mixed mutation", "mutation { deleteMyAccount createCardgroup(input: {name: \"Deck\"}) { __typename } }", 1, gqlerr.CodeDisplayNameRequired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkDisplayNameOperation(t, tc.query, ucerr.ErrDisplayNameMissing, tc.calls, tc.code)
		})
	}
}

func TestDisplayNameGateMiddleware_NamedUserPasses(t *testing.T) {
	checkDisplayNameOperation(t, "{ users(first: 1) { __typename } }", nil, 1, "")
}

func TestDisplayNameGateMiddleware_InfraErrorIsInternal(t *testing.T) {
	checkDisplayNameOperation(t, "{ users(first: 1) { __typename } }", errors.New("offline"), 1, gqlerr.CodeInternal)
}
