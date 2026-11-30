package repository_test

import (
	"context"
	"testing"
)

func seedUserRole(t *testing.T, ctx context.Context, userID, roleID string) {
	t.Helper()
	if _, err := sqlDBHandle(t).ExecContext(ctx,
		`INSERT INTO public.user_roles (user_id, role_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		userID, roleID,
	); err != nil {
		t.Fatalf("seedUserRole(%s, %s): %v", userID, roleID, err)
	}
}
