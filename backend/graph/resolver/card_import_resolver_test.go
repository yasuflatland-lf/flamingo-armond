package resolver_test

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/transport"

	"backend/graph/generated"
	"backend/graph/resolver"
	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase"
)

type cardImportResolverCardgroupRepo struct{}

func (cardImportResolverCardgroupRepo) FindByID(_ context.Context, _ string) (*domain.Cardgroup, error) {
	return nil, nil
}

type mockUserRoleRepository struct {
	isAdmin bool
	err     error
}

func (m *mockUserRoleRepository) HasRole(_ context.Context, _ string, _ domain.RoleName) (bool, error) {
	return m.isAdmin, m.err
}

func (m *mockUserRoleRepository) HasRoleTx(_ context.Context, _ repository.Tx, _ string, _ domain.RoleName) (bool, error) {
	return m.isAdmin, m.err
}

func newCardImportOnlySrv() *handler.Server {
	cardImportUC := usecase.NewCardImportUsecase(cardImportResolverCardgroupRepo{}, nil, nil)
	r := resolver.NewResolver(nil, nil, nil, nil, cardImportUC, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	srv := handler.New(generated.NewExecutableSchema(generated.Config{Resolvers: r}))
	srv.AddTransport(transport.POST{})
	return srv
}

func validateCardImportQuery(payload string) string {
	return `{"query":"{ validateCardImport(input: { payload: \"` + payload + `\" }) { valid parsedCards { front back line } errors { line message kind } } }"}`
}

func TestValidateCardImport_AuthenticatedHappyPath(t *testing.T) {
	t.Parallel()

	srv := newCardImportOnlySrv()
	// Use UTF-8 byte literals to keep the source ASCII-only.
	raw := "apple\xe3\x80\x80\xe3\x82\x8a\xe3\x82\x93\xe3\x81\x94"
	payload := base64.StdEncoding.EncodeToString([]byte(raw))
	resp := gqlRequest(t, srv, authedCtx("u1"), validateCardImportQuery(payload))

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	result, _ := data["validateCardImport"].(map[string]any)
	if result == nil {
		t.Fatalf("expected data.validateCardImport, got nil; response: %v", resp)
	}
	if result["valid"] != true {
		t.Fatalf("expected valid=true, got %v", result["valid"])
	}
	words, _ := result["parsedCards"].([]any)
	if len(words) != 1 {
		t.Fatalf("expected 1 parsedCard, got %d", len(words))
	}
	errs, _ := result["errors"].([]any)
	if len(errs) != 0 {
		t.Fatalf("expected 0 errors, got %d: %v", len(errs), errs)
	}
}

type mockCardImportUsecase struct {
	returnOut     usecase.ImportCardsOutput
	importPayload usecase.ImportText
	validateInput usecase.ValidateCardImportInput
}

func (m *mockCardImportUsecase) Import(_ context.Context, in usecase.ImportCardsInput) (usecase.ImportCardsOutput, error) {
	m.importPayload = in.Payload
	return m.returnOut, nil
}

func (m *mockCardImportUsecase) Validate(_ context.Context, in usecase.ValidateCardImportInput) (usecase.ValidateCardImportOutcome, error) {
	m.validateInput = in
	return usecase.ValidateCardImportOutcome{}, nil
}

func newImportCardsSrv(cardImportUC usecase.CardImportUsecase) *handler.Server {
	r := resolver.NewResolver(nil, nil, nil, nil, cardImportUC, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	srv := handler.New(generated.NewExecutableSchema(generated.Config{Resolvers: r}))
	srv.AddTransport(transport.POST{})
	return srv
}

func importCardsMutation(cardgroupID, payload string) string {
	return `{"query":"mutation { importCards(input: { cardgroupId: \"` + cardgroupID + `\", payload: \"` + payload + `\" }) { inserted updated errors { line message kind } } }"}`
}

func TestCardImport_AnonymousForwardsEmptyPayload(t *testing.T) {
	t.Parallel()
	mock := &mockCardImportUsecase{
		importPayload: usecase.ImportText{Text: "unset"},
		validateInput: usecase.ValidateCardImportInput{Payload: usecase.ImportText{Text: "unset"}},
	}
	srv := newImportCardsSrv(mock)
	const payload = "YXBwbGUgZnJ1aXQ="
	resp := gqlRequest(t, srv, t.Context(), importCardsMutation("cg-1", payload))
	require.NotContains(t, resp, "errors")
	assert.Equal(t, usecase.ImportText{}, mock.importPayload)

	resp = gqlRequest(t, srv, t.Context(), validateCardImportQuery(payload))
	require.NotContains(t, resp, "errors")
	require.Equal(t, usecase.ImportText{}, mock.validateInput.Payload)
}

func TestCardImport_ForwardsMalformedPayload(t *testing.T) {
	t.Parallel()
	mock := &mockCardImportUsecase{}
	srv := newImportCardsSrv(mock)
	ctx := authedCtx("u1")
	resp := gqlRequest(t, srv, ctx, importCardsMutation("cg-1", "not base64!"))
	require.NotContains(t, resp, "errors")
	require.Equal(t, usecase.ImportText{Malformed: true}, mock.importPayload)

	resp = gqlRequest(t, srv, ctx, validateCardImportQuery("not base64!"))
	require.NotContains(t, resp, "errors")
	require.Equal(t, usecase.ImportText{Malformed: true}, mock.validateInput.Payload)
}

func TestImportCards_ResolverHappyPath(t *testing.T) {
	t.Parallel()

	mock := &mockCardImportUsecase{
		returnOut: usecase.ImportCardsOutput{
			Inserted: 7,
			Updated:  3,
			Errors: []usecase.CardImportError{
				{Line: 5, Message: "duplicate", Kind: usecase.CardImportErrKindDuplicate},
			},
		},
	}
	srv := newImportCardsSrv(mock)
	payload := base64.StdEncoding.EncodeToString([]byte("apple fruit"))
	resp := gqlRequest(t, srv, authedCtx("u1"), importCardsMutation("cg-1", payload))
	require.Equal(t, usecase.ImportText{Text: "apple fruit"}, mock.importPayload)

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected top-level errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	result, _ := data["importCards"].(map[string]any)
	if result == nil {
		t.Fatalf("expected data.importCards, got nil; response: %v", resp)
	}

	if got, _ := result["inserted"].(float64); int(got) != 7 {
		t.Fatalf("expected inserted=7, got %v", result["inserted"])
	}
	if got, _ := result["updated"].(float64); int(got) != 3 {
		t.Fatalf("expected updated=3, got %v", result["updated"])
	}

	errs, _ := result["errors"].([]any)
	if len(errs) != 1 {
		t.Fatalf("expected 1 error entry, got %d: %v", len(errs), errs)
	}
	firstErr, _ := errs[0].(map[string]any)
	if line, _ := firstErr["line"].(float64); int(line) != 5 {
		t.Fatalf("expected errors[0].line=5, got %v", firstErr["line"])
	}
	if msg, _ := firstErr["message"].(string); msg != "duplicate" {
		t.Fatalf("expected errors[0].message=%q, got %q", "duplicate", msg)
	}
}

func TestImportCards_ResolverMapsValidationErrorLine(t *testing.T) {
	t.Parallel()

	mock := &mockCardImportUsecase{
		returnOut: usecase.ImportCardsOutput{
			Inserted: 0,
			Updated:  1,
			Errors: []usecase.CardImportError{
				{
					Line:    3,
					Message: "duplicated front (apple) was overridden with the new back (fruit)",
					Kind:    usecase.CardImportErrKindDuplicate,
					Front:   "apple",
					Back:    "fruit",
				},
			},
		},
	}
	srv := newImportCardsSrv(mock)
	payload := base64.StdEncoding.EncodeToString([]byte("apple fruit"))
	resp := gqlRequest(t, srv, authedCtx("u1"), importCardsMutation("cg-1", payload))

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected top-level errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	result, _ := data["importCards"].(map[string]any)
	if result == nil {
		t.Fatalf("expected data.importCards, got nil; response: %v", resp)
	}

	errs, _ := result["errors"].([]any)
	if len(errs) != 1 {
		t.Fatalf("expected 1 error entry, got %d: %v", len(errs), errs)
	}
	entry, _ := errs[0].(map[string]any)
	if line, _ := entry["line"].(float64); int(line) != 3 {
		t.Fatalf("expected errors[0].line=3, got %v", entry["line"])
	}
}

func TestValidateCardImport_PassesTarget(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		arg  string
		want usecase.CardImportTarget
	}{
		{"", usecase.CardImportTargetCardgroup},
		{"target: MASTER_CARDGROUP,", usecase.CardImportTargetMasterCardgroup},
	} {
		mock := &mockCardImportUsecase{}
		query := strings.Replace(validateCardImportQuery("YQ=="), "payload:", tc.arg+" payload:", 1)
		resp := gqlRequest(t, newImportCardsSrv(mock), authedCtx("u1"), query)
		require.NotContains(t, resp, "errors")
		require.Equal(t, usecase.ValidateCardImportInput{
			Payload: usecase.ImportText{Text: "a"},
			Target:  tc.want,
		}, mock.validateInput)
	}
}

func TestValidateCardImport_ResolverKind(t *testing.T) {
	t.Parallel()
	raw := "orphan\napple " + strings.Repeat(string(rune(0x3042)), domain.CardTextMax+1)
	payload := base64.StdEncoding.EncodeToString([]byte(raw))
	resp := gqlRequest(t, newCardImportOnlySrv(), authedCtx("u1"), validateCardImportQuery(payload))
	require.NotContains(t, resp, "errors")
	result := resp["data"].(map[string]any)["validateCardImport"].(map[string]any)
	errs := result["errors"].([]any)
	require.Len(t, errs, 2)
	require.Equal(t, "FRONT_ONLY", errs[0].(map[string]any)["kind"])
	require.Equal(t, "INVALID_ROW", errs[1].(map[string]any)["kind"])
}

func TestValidateCardImport_ResolverKindHard(t *testing.T) {
	t.Parallel()
	payload := base64.StdEncoding.EncodeToString([]byte("   "))
	resp := gqlRequest(t, newCardImportOnlySrv(), authedCtx("u1"), validateCardImportQuery(payload))
	require.NotContains(t, resp, "errors")
	result := resp["data"].(map[string]any)["validateCardImport"].(map[string]any)
	errs := result["errors"].([]any)
	require.Len(t, errs, 1)
	require.Equal(t, "HARD", errs[0].(map[string]any)["kind"])
}

func TestImportCards_ResolverKindDuplicate(t *testing.T) {
	t.Parallel()

	mock := &mockCardImportUsecase{
		returnOut: usecase.ImportCardsOutput{
			Inserted: 1,
			Updated:  0,
			Errors: []usecase.CardImportError{
				{
					Line:    1,
					Message: "duplicated front (apple) was overridden with the new back (fruit)",
					Kind:    usecase.CardImportErrKindDuplicate,
					Front:   "apple",
					Back:    "fruit",
				},
			},
		},
	}
	srv := newImportCardsSrv(mock)
	payload := base64.StdEncoding.EncodeToString([]byte("apple fruit"))
	resp := gqlRequest(t, srv, authedCtx("u1"), importCardsMutation("cg-1", payload))

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected top-level errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	result, _ := data["importCards"].(map[string]any)
	if result == nil {
		t.Fatalf("expected data.importCards, got nil; response: %v", resp)
	}
	errs, _ := result["errors"].([]any)
	if len(errs) != 1 {
		t.Fatalf("expected 1 error entry, got %d: %v", len(errs), errs)
	}
	entry, _ := errs[0].(map[string]any)

	if kind, _ := entry["kind"].(string); kind != "DUPLICATE" {
		t.Fatalf("errors[0].kind = %q, want %q", kind, "DUPLICATE")
	}
}
