package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"backend/graph/generated"
	"backend/graph/resolver"
	"backend/internal/auth"
	"backend/internal/database"
	"backend/internal/gqlerr"
	"backend/internal/handler/notionsync"
	"backend/internal/usecase"
	"backend/internal/usecase/ucerr"
)

func newGraphQLTestServer(t *testing.T, f *jwtFixture) (*httptest.Server, *database.DB) {
	t.Helper()
	ctx := t.Context()
	cfg := auth.Config{JWKSURL: f.jwksURL, Audience: f.audience, Issuer: f.issuer}
	kf, err := auth.NewJWKSKeyfunc(ctx, cfg)
	if err != nil {
		t.Fatalf("jwks keyfunc: %v", err)
	}
	mw, err := auth.AuthMiddleware(kf, cfg)
	if err != nil {
		t.Fatalf("auth middleware: %v", err)
	}

	db, err := database.Open(ctx, database.Config{URL: testDBURL})
	if err != nil {
		t.Fatalf("db open: %v", err)
	}
	t.Cleanup(db.Close)

	logger := slog.New(slog.DiscardHandler)
	repos := newAppRepos(db, logger)
	authSvc := auth.NewService(repos.userRole)
	gate := usecase.NewAdminGate(authSvc, repos.userRole)
	resolvers, ping, syncHandler, err := buildResolver(repos, gate, logger, notionsync.EnvConfig{}, true, "test-token")
	require.NoError(t, err)
	ts := httptest.NewServer(newRouter(resolvers, usecase.NewDisplayNameGate(repos.user), mw, repos.loaderDeps(), ping, syncHandler, false))
	t.Cleanup(ts.Close)
	return ts, db
}

type stubDisplayNameGate struct{ err error }

func (g stubDisplayNameGate) Require(context.Context) error { return g.err }

func requireDisplayNameError(t *testing.T, resp map[string]any) {
	t.Helper()
	require.Contains(t, resp, "data")
	require.Nil(t, resp["data"])
	errs, _ := resp["errors"].([]any)
	require.Len(t, errs, 1)
	require.Equal(t, string(gqlerr.CodeDisplayNameRequired), errs[0].(map[string]any)["extensions"].(map[string]any)["code"])
}

func TestGraphQLServer_InstallsDisplayNameGate(t *testing.T) {
	r := resolver.NewResolver(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	ts := httptest.NewServer(newGraphQLServer(r, stubDisplayNameGate{err: ucerr.ErrDisplayNameMissing}, false))
	t.Cleanup(ts.Close)
	requireDisplayNameError(t, postGraphQL(t, ts.URL, `{"query":"{ users(first: 1) { __typename } }"}`, ""))
	health := postGraphQL(t, ts.URL, `{"query":"{ health }"}`, "")
	require.Empty(t, health["errors"])
	require.Equal(t, map[string]any{"health": "ok"}, health["data"])
}

func TestNewGraphQLServer_PanicsOnNilDisplayNameGate(t *testing.T) {
	require.Panics(t, func() { newGraphQLServer(&resolver.Resolver{}, nil, false) })
}

func TestGraphQL_PanicRecovery_ReturnsINTERNAL(t *testing.T) {
	t.Parallel()
	// Leave the user usecase nil to trigger a panic in Me.
	r := resolver.NewResolver(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	ts := httptest.NewServer(newGraphQLServer(r, stubDisplayNameGate{}, false))
	t.Cleanup(ts.Close)
	resp := postGraphQL(t, ts.URL, `{"query": "{ me { id } }"}`, "")
	errs, _ := resp["errors"].([]any)
	require.Len(t, errs, 1, "%v", resp)
	first := errs[0].(map[string]any)
	require.Equal(t, "internal server error", first["message"])
	ext, _ := first["extensions"].(map[string]any)
	require.Equal(t, "INTERNAL", ext["code"])
}

func TestWiring_EveryRootFieldSucceeds(t *testing.T) {
	f := newJWTFixture(t)
	ts, db := newGraphQLTestServer(t, f)
	caller := insertNamedAuthUser(t, t.Context())
	otherAdmin := insertAuthUser(t, t.Context())
	for _, id := range []string{caller, otherAdmin} {
		result := db.GORM.Exec("INSERT INTO user_roles (user_id, role_id) SELECT ?, id FROM roles WHERE name = 'admin'", id)
		require.NoError(t, result.Error)
		require.EqualValues(t, 1, result.RowsAffected)
	}
	t.Cleanup(func() {
		require.NoError(t, db.GORM.Exec("DELETE FROM user_roles WHERE user_id IN ?", []string{caller, otherAdmin}).Error)
	})
	token := f.sign(t, caller)
	suffix := uuid.NewString()
	type object = map[string]any
	vars := object{
		"target":  insertAuthUser(t, t.Context()),
		"name":    "wiring-" + suffix,
		"renamed": "edited-" + suffix,
		"payload": base64.StdEncoding.EncodeToString([]byte("book \u672c\n")),
	}

	saveID := func(key, field string) func(*testing.T, object) {
		return func(t *testing.T, result object) {
			id, _ := result[field].(object)["id"].(string)
			require.NotEmpty(t, id)
			vars[key] = id
		}
	}
	saveImportedID := func(key string) func(*testing.T, object) {
		return func(t *testing.T, result object) {
			edges := result["edges"].([]any)
			require.Len(t, edges, 1)
			saveID(key, "node")(t, edges[0].(object))
		}
	}

	checkInserted := func(t *testing.T, r object) { require.EqualValues(t, 1, r["inserted"]) }

	steps := []struct {
		field    string
		document string
		want     any
		check    func(*testing.T, object)
	}{
		{"health", `{ __typename health }`, "ok", nil},
		{"me", `{ me { __typename id roles { name } } }`, "User", func(t *testing.T, r object) {
			require.Equal(t, caller, r["id"])
			require.Contains(t, r["roles"], object{"name": "admin"})
		}},
		{"updateProfile", `mutation { updateProfile(input: {displayName: "Wiring"}) { __typename } }`, "UpdateProfileSuccess", nil},
		{"updateLearnDisplayMode", `mutation { updateLearnDisplayMode(mode: ALWAYS_VISIBLE) { __typename learnDisplayMode } }`, "User", func(t *testing.T, r object) { require.Equal(t, "ALWAYS_VISIBLE", r["learnDisplayMode"]) }},
		{"updateNewCardRatio", `mutation { updateNewCardRatio(numerator: 1, denominator: 2) { __typename newCardRatio { numerator denominator } } }`, "User", func(t *testing.T, r object) {
			require.Equal(t, object{"numerator": float64(1), "denominator": float64(2)}, r["newCardRatio"])
		}},

		{"createRole", `mutation($name: String!) { createRole(name: $name) { __typename ... on CreateRoleSuccess { role { id } } } }`, "CreateRoleSuccess", saveID("role", "role")},
		{"roles", `{ roles { __typename } }`, "Role", nil},
		{"role", `query($role: ID!) { role(id: $role) { __typename } }`, "Role", nil},
		{"updateRole", `mutation($role: ID!, $renamed: String!) { updateRole(id: $role, name: $renamed) { __typename } }`, "UpdateRoleSuccess", nil},
		{"users", `{ users(first: 1) { __typename } }`, "UserConnection", nil},
		{"adminUser", `query($target: ID!) { adminUser(id: $target) { __typename version } }`, "User", func(t *testing.T, r object) { vars["version"] = r["version"] }},
		{"adminEditUser", `mutation($target: ID!, $version: Int!, $role: ID!) {
			adminEditUser(id: $target, input: {expectedVersion: $version, displayName: "Edited", roleIds: [$role]}) {
				__typename ... on AdminEditUserSuccess { user { roles { id } } }
		} }`, "AdminEditUserSuccess", func(t *testing.T, r object) {
			require.Contains(t, r["user"].(object)["roles"], object{"id": vars["role"]})
		}},
		{"adminDeleteUser", `mutation($target: ID!) { __typename adminDeleteUser(id: $target) }`, true, nil},
		{"deleteRole", `mutation($role: ID!) { __typename deleteRole(id: $role) }`, true, nil},

		{"createCardgroup", `mutation { createCardgroup(input: {name: "Study"}) { __typename ... on CreateCardgroupSuccess { cardgroup { id } } } }`, "CreateCardgroupSuccess", saveID("deck", "cardgroup")},
		{"myCardgroupsConnection", `{ myCardgroupsConnection { __typename } }`, "CardgroupConnection", nil},
		{"cardgroup", `query($deck: ID!) { cardgroup(id: $deck) { __typename } }`, "Cardgroup", nil},
		{"updateCardgroup", `mutation($deck: ID!) { updateCardgroup(id: $deck, input: {name: "Practice"}) { __typename } }`, "UpdateCardgroupSuccess", nil},
		{"setLastViewedCardgroup", `mutation($deck: ID!) { setLastViewedCardgroup(cardgroupId: $deck) { __typename } }`, "SetLastViewedCardgroupSuccess", nil},
		{"createCard", `mutation($deck: ID!) { createCard(input: {cardgroupId: $deck, front: "apple", back: "fruit"}) { __typename ... on CreateCardSuccess { card { id } } } }`, "CreateCardSuccess", saveID("card", "card")},
		{"updateCard", `mutation($card: ID!) { updateCard(id: $card, input: {back: "red fruit"}) { __typename } }`, "UpdateCardSuccess", nil},
		{"learnNextDueCards", `query($deck: ID!) { learnNextDueCards(cardgroupId: $deck) {
			__typename id cefrLevel userCardState { state } cardgroup { id }
		} }`, "Card", func(t *testing.T, r object) {
			require.Equal(t, vars["card"], r["id"])
			require.Equal(t, "A1", r["cefrLevel"])
			require.Equal(t, object{"state": float64(0)}, r["userCardState"])
			require.Equal(t, object{"id": vars["deck"]}, r["cardgroup"])
		}},
		{"handleSwipe", `mutation($deck: ID!, $card: ID!) { handleSwipe(input: {cardgroupId: $deck, cardId: $card, rating: 4}) { __typename ... on HandleSwipeSuccess { cardId } } }`, "HandleSwipeSuccess", func(t *testing.T, r object) { require.Equal(t, vars["card"], r["cardId"]) }},
		{"practiceTodaysCards", `query($deck: ID!) { practiceTodaysCards(cardgroupId: $deck) { __typename id } }`, "Card", func(t *testing.T, r object) { require.Equal(t, vars["card"], r["id"]) }},
		{"myLearningStats", `{ myLearningStats { __typename ownsAnyDeck } }`, "LearningStats", func(t *testing.T, r object) { require.Equal(t, true, r["ownsAnyDeck"]) }},
		{"deleteCard", `mutation($card: ID!) { __typename deleteCard(id: $card) }`, true, nil},
		{"validateCardImport", `query($payload: String!) { validateCardImport(input: {payload: $payload}) { __typename valid } }`, "CardImportValidationResult", func(t *testing.T, r object) { require.Equal(t, true, r["valid"]) }},
		{"importCards", `mutation($deck: ID!, $payload: String!) { importCards(input: {cardgroupId: $deck, payload: $payload}) { __typename inserted } }`, "ImportCardsPayload", checkInserted},
		{"cardsByCardgroupConnection", `query($deck: ID!) { cardsByCardgroupConnection(cardgroupId: $deck) { __typename edges { node { id } } } }`, "CardConnection", saveImportedID("imported")},
		{"deleteCards", `mutation($imported: ID!) { __typename deleteCards(ids: [$imported]) }`, float64(1), nil},
		{"deleteCardgroup", `mutation($deck: ID!) { __typename deleteCardgroup(id: $deck) }`, true, nil},

		{"adminCreateMasterCardgroup", `mutation($name: String!) { adminCreateMasterCardgroup(input: {name: $name}) { __typename ... on CreateMasterCardgroupSuccess { master { id } } } }`, "CreateMasterCardgroupSuccess", saveID("master", "master")},
		{"adminUpdateMasterCardgroup", `mutation($master: ID!, $renamed: String!) { adminUpdateMasterCardgroup(id: $master, input: {name: $renamed}) { __typename } }`, "UpdateMasterCardgroupSuccess", nil},
		{"adminMasters", `{ adminMasters { __typename } }`, "MasterCatalogConnection", nil},
		{"adminMaster", `query($master: ID!) { adminMaster(id: $master) { __typename } }`, "MasterCardgroup", nil},
		{"adminCreateMasterCard", `mutation($master: ID!) { adminCreateMasterCard(input: {masterCardgroupId: $master, front: "apple", back: "fruit"}) { __typename ... on CreateMasterCardSuccess { masterCard { id } } } }`, "CreateMasterCardSuccess", saveID("masterCard", "masterCard")},
		{"adminUpdateMasterCard", `mutation($masterCard: ID!) { adminUpdateMasterCard(id: $masterCard, input: {back: "red fruit"}) { __typename } }`, "UpdateMasterCardSuccess", nil},
		{"adminDeleteMasterCard", `mutation($masterCard: ID!) { __typename adminDeleteMasterCard(id: $masterCard) }`, true, nil},
		{"adminImportMasterCards", `mutation($master: ID!, $payload: String!) { adminImportMasterCards(input: {masterCardgroupId: $master, payload: $payload}) { __typename inserted } }`, "ImportCardsPayload", checkInserted},
		{"adminMasterCardsConnection", `query($master: ID!) { adminMasterCardsConnection(masterCardgroupId: $master) { __typename edges { node { id } } } }`, "MasterCardConnection", saveImportedID("masterImport")},
		{"adminPublishMasterCardgroup", `mutation($master: ID!) { adminPublishMasterCardgroup(id: $master) { __typename } }`, "PublishMasterCardgroupSuccess", nil},
		{"masterCatalog", `{ masterCatalog { __typename } }`, "MasterCatalogConnection", nil},
		{"masterCardgroup", `query($master: ID!) { masterCardgroup(id: $master) { __typename } }`, "MasterCardgroup", nil},
		{"masterCardsConnection", `query($master: ID!) { masterCardsConnection(masterCardgroupId: $master) { __typename } }`, "MasterCardConnection", nil},
		{"importMasterCardgroup", `mutation($master: ID!) { importMasterCardgroup(masterCardgroupId: $master) { __typename ... on ImportMasterCardgroupSuccess { cardgroup { id } } } }`, "ImportMasterCardgroupSuccess", saveID("copy", "cardgroup")},
		{"mergeMasterCardgroupPreview", `query($master: ID!, $copy: ID!) { mergeMasterCardgroupPreview(input: {masterCardgroupId: $master, cardgroupId: $copy}) { __typename } }`, "MergeMasterCardgroupPreview", nil},
		{"mergeMasterCardgroup", `mutation($master: ID!, $copy: ID!) { mergeMasterCardgroup(input: {masterCardgroupId: $master, cardgroupId: $copy}) { __typename } }`, "MergeMasterCardgroupSuccess", nil},
		{"seedDefaultStarterCardgroups", `mutation { seedDefaultStarterCardgroups { __typename } }`, "SeedDefaultStartersPayload", nil},
		{"adminUnpublishMasterCardgroup", `mutation($master: ID!) { adminUnpublishMasterCardgroup(id: $master) { __typename } }`, "MasterCardgroup", nil},
		{"adminDeleteMasterCards", `mutation($masterImport: ID!) { __typename adminDeleteMasterCards(ids: [$masterImport]) }`, float64(1), nil},
		{"adminDeleteMasterCardgroup", `mutation($master: ID!) { __typename adminDeleteMasterCardgroup(id: $master) }`, true, nil},
		{"deleteMyAccount", `mutation { __typename deleteMyAccount }`, true, nil},
	}

	schema := generated.NewExecutableSchema(generated.Config{}).Schema()
	var fields, covered []string
	for _, field := range slices.Concat(schema.Query.Fields, schema.Mutation.Fields) {
		if !strings.HasPrefix(field.Name, "__") {
			fields = append(fields, field.Name)
		}
	}
	for _, step := range steps {
		covered = append(covered, step.field)
	}
	require.ElementsMatch(t, fields, covered)

	for _, step := range steps {
		if !t.Run(step.field, func(t *testing.T) {
			body, err := json.Marshal(object{"query": step.document, "variables": vars})
			require.NoError(t, err)
			resp := postGraphQL(t, ts.URL+"/query", string(body), token)
			require.Empty(t, resp["errors"])
			data, _ := resp["data"].(object)
			require.Contains(t, data, step.field)
			result := data[step.field]
			if list, ok := result.([]any); ok {
				require.NotEmpty(t, list)
				for _, item := range list[1:] {
					require.Equal(t, step.want, item.(object)["__typename"])
				}
				result = list[0]
			}
			if obj, ok := result.(object); ok {
				require.Equal(t, step.want, obj["__typename"], "%v", obj)
				if step.check != nil {
					step.check(t, obj)
				}
			} else {
				root := schema.Mutation
				if schema.Query.Fields.ForName(step.field) != nil {
					root = schema.Query
				}
				require.Equal(t, root.Name, data["__typename"])
				require.Equal(t, step.want, result)
			}
		}) {
			// Later steps depend on the IDs and state produced by this step.
			return
		}
	}
}
