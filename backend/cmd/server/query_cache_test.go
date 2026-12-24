package main

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/99designs/gqlgen/graphql"
	"github.com/stretchr/testify/require"
	"github.com/vektah/gqlparser/v2/ast"

	"backend/graph/resolver"
)

func TestQueryCache_SkipsOversizedDocuments(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	cache := newQueryCache()
	doc := &ast.QueryDocument{}
	key := strings.Repeat("x", maxCachedQueryTextLen)
	cache.Add(ctx, key, doc)
	cache.Add(ctx, key+"x", doc)

	got, ok := cache.Get(ctx, key)
	require.True(t, ok)
	require.Same(t, doc, got)
	_, ok = cache.Get(ctx, key+"x")
	require.False(t, ok)
}

func TestQueryCache_QueryTextLimit(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	cache := newQueryCache()
	doc := &ast.QueryDocument{}
	introspection := strings.Repeat("x", 2100)
	oversized := strings.Repeat("x", 4097)
	cache.Add(ctx, introspection, doc)
	cache.Add(ctx, oversized, doc)

	got, ok := cache.Get(ctx, introspection)
	require.True(t, ok)
	require.Same(t, doc, got)
	_, ok = cache.Get(ctx, oversized)
	require.False(t, ok)
}

func TestQueryCache_EvictsBeyondCapacity(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	cache := newQueryCache()
	for i := range 201 {
		cache.Add(ctx, strconv.Itoa(i), &ast.QueryDocument{})
	}

	_, ok := cache.Get(ctx, "0")
	require.False(t, ok)
	for i := 1; i <= 200; i++ {
		_, ok := cache.Get(ctx, strconv.Itoa(i))
		require.True(t, ok, "missing entry %d", i)
	}
}

func TestNewGraphQLServer_ReusesParsedDocument(t *testing.T) {
	t.Parallel()
	srv := newGraphQLServer(&resolver.Resolver{}, stubDisplayNameGate{}, false)
	var docs []*ast.QueryDocument
	srv.AroundOperations(func(ctx context.Context, next graphql.OperationHandler) graphql.ResponseHandler {
		docs = append(docs, graphql.GetOperationContext(ctx).Doc)
		return next(ctx)
	})
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)

	for range 2 {
		resp := postGraphQL(t, ts.URL, `{"query":"{ __typename }"}`, "")
		require.Empty(t, resp["errors"])
	}
	require.Len(t, docs, 2)
	require.NotNil(t, docs[0])
	require.Same(t, docs[0], docs[1])
}

func buildOverLimitComplexityQuery() string {
	var sb strings.Builder
	sb.WriteString(`{"query":"query {`)
	for i := 1; i <= 21; i++ {
		fmt.Fprintf(&sb, " a%d: me { id displayName bio avatarUrl }", i)
	}
	sb.WriteString(` }"}`)
	return sb.String()
}

func TestNewGraphQLServer_CachedDocumentStillChecksComplexity(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(newGraphQLServer(&resolver.Resolver{}, stubDisplayNameGate{}, false))
	t.Cleanup(ts.Close)
	body := buildOverLimitComplexityQuery()

	for range 2 {
		resp := postGraphQL(t, ts.URL, body, "")
		errs, _ := resp["errors"].([]any)
		require.Len(t, errs, 1, "%v", resp)
		first := errs[0].(map[string]any)
		ext, _ := first["extensions"].(map[string]any)
		require.Equal(t, "COMPLEXITY_LIMIT_EXCEEDED", ext["code"])
	}
}
