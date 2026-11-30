package repository_test

// Tests for RoleRepository Create, Update, Delete, and FindByID methods.
//
// TestMain, testDB, insertAuthUser, and sqlDBHandle are defined in user_test.go
// and shared across this package. insertRole is defined in user_role_assign_test.go.

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"backend/internal/domain"
	"backend/internal/repository"
)

// ---------------------------------------------------------------------------
// FindByID
// ---------------------------------------------------------------------------

func TestRoleRepository_FindByID_Success(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)

	// "admin" is seeded by the initial migration.
	admin, err := repo.FindByName(ctx, "admin")
	if err != nil {
		t.Fatalf("FindByName(admin): %v", err)
	}

	got, err := repo.FindByID(ctx, admin.ID)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if got.ID != admin.ID {
		t.Errorf("FindByID.ID = %q, want %q", got.ID, admin.ID)
	}
	if got.Name != "admin" {
		t.Errorf("FindByID.Name = %q, want admin", got.Name)
	}
}

func TestRoleRepository_FindByID_NotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)

	_, err := repo.FindByID(ctx, uuid.NewString())
	if !errors.Is(err, repository.ErrRoleNotFound) {
		t.Fatalf("FindByID(missing): want ErrRoleNotFound, got %v", err)
	}
	// ErrRoleNotFound is joined with ErrNotFound for backward compat.
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("FindByID(missing): want errors.Is(_, ErrNotFound) true, got %v", err)
	}
}

// ---------------------------------------------------------------------------
// FindByIDsTx
// ---------------------------------------------------------------------------

func TestRoleRepository_FindByIDsTx_ReturnsRolesInTx(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)

	nameA := "find-ids-tx-a-" + uuid.NewString()
	nameB := "find-ids-tx-b-" + uuid.NewString()
	roleAID := insertRole(t, ctx, nameA)
	roleBID := insertRole(t, ctx, nameB)
	missing := uuid.NewString()

	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		got, err := repo.FindByIDsTx(ctx, tx, []string{roleAID, missing, roleBID})
		require.NoError(t, err)
		require.Len(t, got, 2)
		require.NotNil(t, got[roleAID])
		require.Nil(t, got[missing])
		require.NotNil(t, got[roleBID])
		require.Equal(t, roleAID, got[roleAID].ID)
		require.Equal(t, domain.RoleName(nameA), got[roleAID].Name)
		require.Equal(t, roleBID, got[roleBID].ID)
		require.Equal(t, domain.RoleName(nameB), got[roleBID].Name)
		return nil
	})
	require.NoError(t, err)
}

// TestRoleRepository_FindByIDsTx_DropsMalformedKeepsValid pins the partial-match
// contract: malformed and urn:uuid: ids are dropped before the IN query, so
// the canonical id is still returned.
func TestRoleRepository_FindByIDsTx_DropsMalformedKeepsValid(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)

	roleID := insertRole(t, ctx, "find-ids-mixed-"+uuid.NewString())
	ids := []string{roleID, "not-a-uuid", "urn:uuid:" + roleID}

	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		got, err := repo.FindByIDsTx(ctx, tx, ids)
		require.NoError(t, err)
		require.Len(t, got, 1)
		require.NotNil(t, got[roleID])
		return nil
	})
	require.NoError(t, err)
}

func TestRoleRepository_FindByIDsTx_NilTx(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)

	_, err := repo.FindByIDsTx(ctx, nil, []string{uuid.NewString()})
	require.Error(t, err)
}

// TestRoleRepository_FindByIDsTx_LocksRowsForUpdate proves FindByIDsTx acquires
// a FOR UPDATE row lock on the matched roles: a second transaction issuing a
// SELECT ... FOR UPDATE NOWAIT against the same row must fail to acquire the
// lock. Mirrors TestCardRepository_FindByIDForUpdateTx_LocksRowForUpdate.
func TestRoleRepository_FindByIDsTx_LocksRowsForUpdate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)

	roleID := insertRole(t, ctx, "find-ids-tx-lock-"+uuid.NewString())

	tx1 := testDB.GORM.WithContext(ctx).Begin()
	require.NoError(t, tx1.Error)
	defer tx1.Rollback()
	got, err := repo.FindByIDsTx(ctx, tx1, []string{roleID})
	require.NoError(t, err)
	require.NotNil(t, got[roleID])

	tx2 := testDB.GORM.WithContext(ctx).Begin()
	require.NoError(t, tx2.Error)
	defer tx2.Rollback()
	var id string
	err = tx2.Raw("SELECT id FROM roles WHERE id = ? FOR UPDATE NOWAIT", roleID).Scan(&id).Error
	require.Error(t, err, "second transaction should fail to acquire a NOWAIT lock on the row held by FindByIDsTx")
}

// ---------------------------------------------------------------------------
// Create
// ---------------------------------------------------------------------------

func newTestRole(t *testing.T, name string) *domain.Role {
	t.Helper()
	role, err := domain.NewRole(domain.RoleName(name))
	require.NoError(t, err)
	return role
}

func TestRoleRepository_Create_Success(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)
	role := newTestRole(t, "test-create-"+uuid.NewString())

	require.NoError(t, repo.Create(ctx, role))
	fetched, err := repo.FindByID(ctx, role.ID)
	require.NoError(t, err)
	require.Equal(t, role, fetched)
}

func TestRoleRepository_Create_RejectsMissingID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)
	role := &domain.Role{Name: domain.RoleName("missing-id-" + uuid.NewString())}

	require.EqualError(t, repo.Create(ctx, nil), "repository: role: create: role id is required")
	require.EqualError(t, repo.Create(ctx, role), "repository: role: create: role id is required")
	_, err := repo.FindByName(ctx, role.Name)
	require.ErrorIs(t, err, repository.ErrRoleNotFound)
}

func TestRoleRepository_Create_Duplicate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)

	name := "dup-role-" + uuid.NewString()
	if err := repo.Create(ctx, newTestRole(t, name)); err != nil {
		t.Fatalf("Create (first): %v", err)
	}

	err := repo.Create(ctx, newTestRole(t, name))
	if !errors.Is(err, repository.ErrRoleDuplicate) {
		t.Fatalf("Create (duplicate): want ErrRoleDuplicate, got %v", err)
	}
	// ErrRoleDuplicate must NOT match ErrNotFound.
	if errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("ErrRoleDuplicate must not match ErrNotFound, got %v", err)
	}
}

// ---------------------------------------------------------------------------
// Update
// ---------------------------------------------------------------------------

func TestRoleRepository_Update_Success(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)

	original := "update-before-" + uuid.NewString()
	created := newTestRole(t, original)
	if err := repo.Create(ctx, created); err != nil {
		t.Fatalf("Create: %v", err)
	}

	newName := "update-after-" + uuid.NewString()
	updated, err := repo.Update(ctx, created.ID, domain.RoleName(newName))
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.ID != created.ID {
		t.Errorf("Update.ID = %q, want %q", updated.ID, created.ID)
	}
	if updated.Name != domain.RoleName(newName) {
		t.Errorf("Update.Name = %q, want %q", updated.Name, newName)
	}

	// Verify persistence via FindByID.
	fetched, err := repo.FindByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("FindByID after Update: %v", err)
	}
	if fetched.Name != domain.RoleName(newName) {
		t.Errorf("FindByID.Name = %q after Update, want %q", fetched.Name, newName)
	}
}

func TestRoleRepository_Update_NotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)

	_, err := repo.Update(ctx, uuid.NewString(), "new-name")
	if !errors.Is(err, repository.ErrRoleNotFound) {
		t.Fatalf("Update(missing id): want ErrRoleNotFound, got %v", err)
	}
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("Update(missing id): want errors.Is(_, ErrNotFound) true, got %v", err)
	}
}

func TestRoleRepository_Update_Duplicate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)

	// Create two distinct roles.
	nameA := "upd-dup-a-" + uuid.NewString()
	nameB := "upd-dup-b-" + uuid.NewString()
	roleA := newTestRole(t, nameA)
	if err := repo.Create(ctx, roleA); err != nil {
		t.Fatalf("Create A: %v", err)
	}
	if err := repo.Create(ctx, newTestRole(t, nameB)); err != nil {
		t.Fatalf("Create B: %v", err)
	}

	// Attempt to rename A to B's name — must return ErrRoleDuplicate.
	_, err := repo.Update(ctx, roleA.ID, domain.RoleName(nameB))
	if !errors.Is(err, repository.ErrRoleDuplicate) {
		t.Fatalf("Update to duplicate name: want ErrRoleDuplicate, got %v", err)
	}
}

// ---------------------------------------------------------------------------
// Delete
// ---------------------------------------------------------------------------

func TestRoleRepository_Delete_Success(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)

	name := "delete-me-" + uuid.NewString()
	role := newTestRole(t, name)
	if err := repo.Create(ctx, role); err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := repo.Delete(ctx, role.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	// The row must no longer exist.
	_, err := repo.FindByID(ctx, role.ID)
	if !errors.Is(err, repository.ErrRoleNotFound) {
		t.Fatalf("FindByID after Delete: want ErrRoleNotFound, got %v", err)
	}
}

func TestRoleRepository_Delete_NotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)

	err := repo.Delete(ctx, uuid.NewString())
	if !errors.Is(err, repository.ErrRoleNotFound) {
		t.Fatalf("Delete(missing id): want ErrRoleNotFound, got %v", err)
	}
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("Delete(missing id): want errors.Is(_, ErrNotFound) true, got %v", err)
	}
}

// TestRoleRepository_Delete_CascadesUserRoles verifies the ON DELETE CASCADE
// behaviour: deleting a role must also remove all user_roles rows that reference it.
func TestRoleRepository_Delete_CascadesUserRoles(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)
	userRoleRepo := repository.NewUserRoleRepository(testDB.GORM)

	// Create a role and a user, assign the role.
	name := "cascade-role-" + uuid.NewString()
	role := newTestRole(t, name)
	if err := repo.Create(ctx, role); err != nil {
		t.Fatalf("Create: %v", err)
	}
	userID := insertAuthUser(t, ctx)
	if err := userRoleRepo.AssignRoleToUser(ctx, userID, role.ID); err != nil {
		t.Fatalf("AssignRoleToUser: %v", err)
	}

	// Delete the role — must succeed (CASCADE removes the user_roles row).
	if err := repo.Delete(ctx, role.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	// The user should now have no roles.
	rolesByUser, err := userRoleRepo.ListByUserIDs(ctx, []string{userID})
	if err != nil {
		t.Fatalf("ListByUserIDs after cascaded Delete: %v", err)
	}
	roles := rolesByUser[userID]
	if len(roles) != 0 {
		t.Fatalf("ListByUserIDs len after cascaded Delete = %d, want 0", len(roles))
	}
}
