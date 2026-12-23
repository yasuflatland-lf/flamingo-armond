package main

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"backend/graph/resolver"
)

func TestNewGraphQLServer_ComplexityLimitBoundary(t *testing.T) {
	ts := httptest.NewServer(newGraphQLServer(&resolver.Resolver{}, stubDisplayNameGate{}, false))
	defer ts.Close()

	query := func(count int) string {
		var sb strings.Builder
		sb.WriteString(`{"query":"query {`)
		for i := 1; i <= count; i++ {
			fmt.Fprintf(&sb, " a%d: health", i)
		}
		sb.WriteString(` }"}`)
		return sb.String()
	}

	resp := postGraphQL(t, ts.URL, query(100), "")
	require.Empty(t, resp["errors"])
	data, _ := resp["data"].(map[string]any)
	require.Len(t, data, 100)

	resp = postGraphQL(t, ts.URL, query(101), "")
	errs, _ := resp["errors"].([]any)
	require.Len(t, errs, 1)
	gqlErr, _ := errs[0].(map[string]any)
	extensions, _ := gqlErr["extensions"].(map[string]any)
	require.Equal(t, "COMPLEXITY_LIMIT_EXCEEDED", extensions["code"])
}
