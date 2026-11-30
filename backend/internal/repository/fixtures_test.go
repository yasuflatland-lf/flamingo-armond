package repository_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"backend/internal/domain"
	"backend/internal/repository"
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

func seedCardgroup(t *testing.T, ctx context.Context, cg *domain.Cardgroup) {
	t.Helper()
	repo := repository.NewCardgroupRepository(testDB.GORM)
	require.NoError(t, testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.CreateTx(ctx, tx, cg)
	}))
}

func roleIDByName(t *testing.T, ctx context.Context, name string) string {
	t.Helper()
	var id string
	if err := sqlDBHandle(t).QueryRowContext(ctx, "SELECT id FROM public.roles WHERE name = $1", name).Scan(&id); err != nil {
		t.Fatalf("roleIDByName(%q): %v", name, err)
	}
	return id
}
