package database_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
)

func callCustomAccessTokenHook(t *testing.T, ctx context.Context, sqlDB *sql.DB, userID string, claims map[string]any) map[string]any {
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

func claimsFromHookResult(t *testing.T, result map[string]any) map[string]any {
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

func appMetadataFromClaims(t *testing.T, claims map[string]any) map[string]any {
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

func TestCustomAccessTokenHook_AdminUserGetsRoleClaim(t *testing.T) {
	ctx := context.Background()
	db := openMigratedDB(t)
	t.Cleanup(func() { db.Close() })

	userID := insertAuthUserForAdmin(t, ctx, db)
	sqlDB := sqlDBForTest(t, db)

	var adminRoleID string
	if err := sqlDB.QueryRowContext(ctx,
		`SELECT id FROM public.roles WHERE name = 'admin'`).Scan(&adminRoleID); err != nil {
		t.Fatalf("query admin role id: %v", err)
	}
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO public.user_roles (user_id, role_id) VALUES ($1, $2)`, userID, adminRoleID); err != nil {
		t.Fatalf("insert user_roles: %v", err)
	}

	result := callCustomAccessTokenHook(t, ctx, sqlDB, userID, map[string]any{
		"app_metadata": map[string]any{},
	})
	claims := claimsFromHookResult(t, result)
	meta := appMetadataFromClaims(t, claims)

	role, ok := meta["role"].(string)
	if !ok {
		t.Fatalf("app_metadata.role missing or not a string: %v", meta)
	}
	if role != "admin" {
		t.Fatalf("app_metadata.role: got %q, want %q", role, "admin")
	}
}

func TestCustomAccessTokenHook_NonAdminUserOmitsRoleClaim(t *testing.T) {
	ctx := context.Background()
	db := openMigratedDB(t)
	t.Cleanup(func() { db.Close() })

	userID := insertAuthUserForAdmin(t, ctx, db)
	sqlDB := sqlDBForTest(t, db)

	result := callCustomAccessTokenHook(t, ctx, sqlDB, userID, map[string]any{
		"app_metadata": map[string]any{},
	})
	claims := claimsFromHookResult(t, result)
	meta := appMetadataFromClaims(t, claims)

	if _, present := meta["role"]; present {
		t.Fatalf("app_metadata.role should be absent for non-admin user, got: %v", meta)
	}
}

func TestCustomAccessTokenHook_PreservesOtherClaims(t *testing.T) {
	ctx := context.Background()
	db := openMigratedDB(t)
	t.Cleanup(func() { db.Close() })

	userID := insertAuthUserForAdmin(t, ctx, db)
	sqlDB := sqlDBForTest(t, db)

	result := callCustomAccessTokenHook(t, ctx, sqlDB, userID, map[string]any{
		"sub": "abc",
		"app_metadata": map[string]any{
			"provider": "google",
		},
		"user_metadata": map[string]any{
			"name": "x",
		},
	})
	claims := claimsFromHookResult(t, result)

	sub, ok := claims["sub"].(string)
	if !ok || sub != "abc" {
		t.Fatalf("claims.sub: got %v, want \"abc\"", claims["sub"])
	}

	meta := appMetadataFromClaims(t, claims)
	provider, ok := meta["provider"].(string)
	if !ok || provider != "google" {
		t.Fatalf("claims.app_metadata.provider: got %v, want \"google\"", meta["provider"])
	}

	rawUserMeta, ok := claims["user_metadata"].(map[string]any)
	if !ok {
		t.Fatalf("claims.user_metadata is not an object: %T", claims["user_metadata"])
	}
	name, ok := rawUserMeta["name"].(string)
	if !ok || name != "x" {
		t.Fatalf("claims.user_metadata.name: got %v, want \"x\"", rawUserMeta["name"])
	}
}

// Prevent a revoked admin from retaining the role claim in their token.
func TestCustomAccessTokenHook_RemovesStaleRoleForNonAdmin(t *testing.T) {
	ctx := context.Background()
	db := openMigratedDB(t)
	t.Cleanup(func() { db.Close() })

	userID := insertAuthUserForAdmin(t, ctx, db)
	sqlDB := sqlDBForTest(t, db)

	result := callCustomAccessTokenHook(t, ctx, sqlDB, userID, map[string]any{
		"app_metadata": map[string]any{
			"role": "admin",
		},
	})
	claims := claimsFromHookResult(t, result)
	meta := appMetadataFromClaims(t, claims)

	if _, present := meta["role"]; present {
		t.Fatalf("app_metadata.role should be cleared for non-admin user, got: %v", meta)
	}
}

func callCustomAccessTokenHookRaw(t *testing.T, ctx context.Context, sqlDB *sql.DB, eventJSON []byte) ([]byte, error) {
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
