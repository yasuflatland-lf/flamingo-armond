package database_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"pgregory.net/rapid"
)

func callCustomAccessTokenHook(t rapid.TB, ctx context.Context, sqlDB *sql.DB, userID string, claims map[string]any) map[string]any {
	t.Helper()

	eventJSON, err := json.Marshal(map[string]any{
		"user_id": userID,
		"claims":  claims,
	})
	if err != nil {
		t.Fatalf("marshal event: %v", err)
	}

	resultJSON, err := callCustomAccessTokenHookRaw(t, ctx, sqlDB, eventJSON)
	if err != nil {
		t.Fatalf("query custom_access_token_hook: %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal(resultJSON, &result); err != nil {
		t.Fatalf("unmarshal result: %v", err)
	}
	return result
}

func claimsFromHookResult(t rapid.TB, result map[string]any) map[string]any {
	t.Helper()
	rawClaims, ok := result["claims"]
	if !ok {
		t.Fatalf("hook result missing claims: %v", result)
	}
	claims, ok := rawClaims.(map[string]any)
	if !ok {
		t.Fatalf("claims is not an object: %T", rawClaims)
	}
	return claims
}

func appMetadataFromClaims(t rapid.TB, claims map[string]any) map[string]any {
	t.Helper()
	raw, ok := claims["app_metadata"]
	if !ok {
		return map[string]any{}
	}
	meta, ok := raw.(map[string]any)
	if !ok {
		t.Fatalf("app_metadata is not an object: %T", raw)
	}
	return meta
}

func hookClaimsObject() *rapid.Generator[map[string]any] {
	text := rapid.StringMatching(`[ -~]{0,16}`)
	// Match the numeric type produced by json.Unmarshal into interface values.
	number := rapid.Map(rapid.Int32(), func(n int32) float64 { return float64(n) })
	scalar := rapid.OneOf(text.AsAny(), number.AsAny(), rapid.Bool().AsAny(), rapid.Just[any](nil))
	value := scalar
	for range 3 {
		value = rapid.OneOf(scalar, rapid.SliceOfN(value, 0, 3).AsAny(), rapid.MapOfN(text, value, 0, 3).AsAny())
	}
	return rapid.MapOfN(text, value, 0, 4)
}

func TestCustomAccessTokenHook_OnlyRoleClaimChanges(t *testing.T) {
	ctx := t.Context()
	db := openMigratedDB(t)
	defer db.Close()
	sqlDB := sqlDBForTest(t, db)
	noRole := insertAuthUserForAdmin(t, ctx, db)
	member := insertAuthUserForAdmin(t, ctx, db)
	admin := insertAuthUserForAdmin(t, ctx, db)
	memberRole := insertRLSRole(t, ctx, sqlDB, uniqueName("member"))
	var adminRole string
	if err := sqlDB.QueryRowContext(ctx, `SELECT id FROM public.roles WHERE name = 'admin'`).Scan(&adminRole); err != nil {
		t.Fatalf("query admin role id: %v", err)
	}
	if _, err := sqlDB.ExecContext(ctx, `INSERT INTO public.user_roles (user_id, role_id) VALUES ($1, $2), ($3, $4)`, member, memberRole, admin, adminRole); err != nil {
		t.Fatalf("insert user_roles: %v", err)
	}

	object := hookClaimsObject()
	rapid.Check(t, func(t *rapid.T) {
		userID := rapid.SampledFrom([]string{noRole, member, admin}).Draw(t, "user")
		claims := object.Draw(t, "claims")
		delete(claims, "app_metadata")
		if rapid.Bool().Draw(t, "metadata present") {
			meta := object.Draw(t, "metadata")
			delete(meta, "role")
			if rapid.Bool().Draw(t, "stale role") {
				meta["role"] = rapid.SampledFrom([]string{"admin", "member"}).Draw(t, "role")
			}
			claims["app_metadata"] = meta
		}
		result := callCustomAccessTokenHook(t, ctx, sqlDB, userID, claims)
		got := claimsFromHookResult(t, result)
		gotMeta := appMetadataFromClaims(t, got)
		role, present := gotMeta["role"]
		if userID == admin {
			if role != "admin" {
				t.Fatalf("admin role: got %v, want admin", role)
			}
		} else if present {
			t.Fatalf("unexpected role for non-admin: %v", role)
		}

		wantMeta := appMetadataFromClaims(t, claims)
		delete(wantMeta, "role")
		delete(gotMeta, "role")
		claims["app_metadata"] = wantMeta
		got["app_metadata"] = gotMeta
		if diff := cmp.Diff(claims, got); diff != "" {
			t.Fatalf("claims excluding app_metadata.role (-want +got):\n%s", diff)
		}
	})
}

func callCustomAccessTokenHookRaw(t rapid.TB, ctx context.Context, sqlDB *sql.DB, eventJSON []byte) ([]byte, error) {
	t.Helper()
	var resultJSON []byte
	err := sqlDB.QueryRowContext(ctx,
		`SELECT public.custom_access_token_hook($1::jsonb)`, eventJSON).Scan(&resultJSON)
	return resultJSON, err
}

func TestCustomAccessTokenHook_RejectsEventWithoutUserId(t *testing.T) {
	ctx := context.Background()
	db := openMigratedDB(t)
	t.Cleanup(func() { db.Close() })

	sqlDB := sqlDBForTest(t, db)

	eventJSON := []byte(`{"claims": {}}`)
	_, err := callCustomAccessTokenHookRaw(t, ctx, sqlDB, eventJSON)
	if err == nil {
		t.Fatalf("expected error for event without user_id, got nil")
	}
	if !strings.Contains(err.Error(), "malformed event") {
		t.Fatalf("expected error to mention \"malformed event\", got: %v", err)
	}
}

func TestCustomAccessTokenHook_RejectsEventWithoutClaims(t *testing.T) {
	ctx := context.Background()
	db := openMigratedDB(t)
	t.Cleanup(func() { db.Close() })

	sqlDB := sqlDBForTest(t, db)

	eventJSON := []byte(`{"user_id": "00000000-0000-0000-0000-000000000000"}`)
	_, err := callCustomAccessTokenHookRaw(t, ctx, sqlDB, eventJSON)
	if err == nil {
		t.Fatalf("expected error for event without claims, got nil")
	}
	if !strings.Contains(err.Error(), "malformed event") {
		t.Fatalf("expected error to mention \"malformed event\", got: %v", err)
	}
}

func TestCustomAccessTokenHook_NonAdminRoleHolderOmitsRoleClaim(t *testing.T) {
	ctx := context.Background()
	db := openMigratedDB(t)
	defer db.Close()

	userID := insertAuthUserForAdmin(t, ctx, db)
	sqlDB := sqlDBForTest(t, db)
	roleID := insertRLSRole(t, ctx, sqlDB, uniqueName("member"))
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO public.user_roles (user_id, role_id) VALUES ($1, $2)`, userID, roleID); err != nil {
		t.Fatalf("insert user_roles: %v", err)
	}

	result := callCustomAccessTokenHook(t, ctx, sqlDB, userID, map[string]any{
		"app_metadata": map[string]any{},
	})
	meta := appMetadataFromClaims(t, claimsFromHookResult(t, result))
	if _, present := meta["role"]; present {
		t.Fatalf("app_metadata.role should be absent for non-admin role holder, got: %v", meta)
	}
}
