package repository_test

import (
	"context"
	"testing"

	"backend/internal/repository"
)

func TestUserRoleRepository_CountAdmins(t *testing.T) {
	// Concurrent role assignments can change the global admin count and make this test flaky.
	ctx := context.Background()
	repo := repository.NewUserRoleRepository(testDB.GORM)

	n, err := repo.CountAdmins(ctx)
	if err != nil {
		t.Fatalf("CountAdmins (before assign): unexpected error: %v", err)
	}

	adminID := roleIDByName(t, ctx, "admin")
	userID := insertAuthUser(t, ctx)
	seedUserRole(t, ctx, userID, adminID)

	n2, err := repo.CountAdmins(ctx)
	if err != nil {
		t.Fatalf("CountAdmins (after assign): unexpected error: %v", err)
	}
	if n2 != n+1 {
		t.Errorf("CountAdmins after assign: want %d, got %d", n+1, n2)
	}
}
