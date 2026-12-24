package repository_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"backend/internal/domain"
	"backend/internal/repository"
)

func TestRoleRepository_FindByID_Success(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)

	// The initial migration seeds the admin role.
	adminID := roleIDByName(t, ctx, "admin")

	got, err := repo.FindByID(ctx, adminID)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if got.ID != adminID {
		t.Errorf("FindByID.ID = %q, want %q", got.ID, adminID)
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
	// Matching ErrNotFound preserves backward compatibility.
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("FindByID(missing): want errors.Is(_, ErrNotFound) true, got %v", err)
	}
}

func TestRoleRepository_FindByIDForUpdateTx_NotFound(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	repo := repository.NewRoleRepository(testDB.GORM)
	for _, id := range []string{uuid.NewString(), "not-a-uuid"} {
		err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
			_, err := repo.FindByIDForUpdateTx(ctx, tx, id)
			return err
		})
		require.ErrorIs(t, err, repository.ErrRoleNotFound)
	}
}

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
		got, err := repo.FindByIDsTx(ctx, repository.NewTxForTest(tx), []string{roleAID, missing, roleBID})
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

func TestRoleRepository_FindByIDsTx_DropsMalformedKeepsValid(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)

	roleID := insertRole(t, ctx, "find-ids-mixed-"+uuid.NewString())
	ids := []string{roleID, "not-a-uuid", "urn:uuid:" + roleID}

	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		got, err := repo.FindByIDsTx(ctx, repository.NewTxForTest(tx), ids)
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

func TestRoleRepository_FindByIDsTx_LocksRowsForUpdate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)

	roleID := insertRole(t, ctx, "find-ids-tx-lock-"+uuid.NewString())

	tx1 := testDB.GORM.WithContext(ctx).Begin()
	require.NoError(t, tx1.Error)
	defer tx1.Rollback()
	got, err := repo.FindByIDsTx(ctx, repository.NewTxForTest(tx1), []string{roleID})
	require.NoError(t, err)
	require.NotNil(t, got[roleID])

	tx2 := testDB.GORM.WithContext(ctx).Begin()
	require.NoError(t, tx2.Error)
	defer tx2.Rollback()
	var id string
	err = tx2.Raw("SELECT id FROM roles WHERE id = ? FOR UPDATE NOWAIT", roleID).Scan(&id).Error
	var pgErr *pgconn.PgError
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, "55P03", pgErr.Code)
}

func newTestRole(t *testing.T, name string) *domain.Role {
	t.Helper()
	role, err := domain.NewRole(domain.RoleName(name))
	require.NoError(t, err)
	return role
}

func TestRoleRepository_CreateTx_Success(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)
	role := newTestRole(t, "test-create-"+uuid.NewString())

	require.NoError(t, repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		return repo.CreateTx(ctx, tx, role)
	}))
	fetched, err := repo.FindByID(ctx, role.ID)
	require.NoError(t, err)
	require.Equal(t, role, fetched)
}

func TestRoleRepository_CreateTx_RejectsMissingID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)
	role := &domain.Role{Name: domain.RoleName("missing-id-" + uuid.NewString())}

	for _, invalid := range []*domain.Role{nil, role} {
		err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
			return repo.CreateTx(ctx, tx, invalid)
		})
		require.EqualError(t, err, "repository: role: create: role id is required")
	}
	var exists bool
	err := sqlDBHandle(t).QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM public.roles WHERE name = $1)", role.Name,
	).Scan(&exists)
	require.NoError(t, err)
	require.False(t, exists)
}

func TestRoleRepository_CreateTx_Duplicate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)

	name := "dup-role-" + uuid.NewString()
	insertRole(t, ctx, name)

	err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		return repo.CreateTx(ctx, tx, newTestRole(t, name))
	})
	if !errors.Is(err, repository.ErrRoleDuplicate) {
		t.Fatalf("Create (duplicate): want ErrRoleDuplicate, got %v", err)
	}
	if errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("ErrRoleDuplicate must not match ErrNotFound, got %v", err)
	}
}

func TestRoleRepository_UpdateTx_Success(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)

	original := "update-before-" + uuid.NewString()
	createdID := insertRole(t, ctx, original)

	newName := "update-after-" + uuid.NewString()
	var updated *domain.Role
	err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		var err error
		updated, err = repo.UpdateTx(ctx, tx, createdID, domain.RoleName(newName))
		return err
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.ID != createdID {
		t.Errorf("Update.ID = %q, want %q", updated.ID, createdID)
	}
	if updated.Name != domain.RoleName(newName) {
		t.Errorf("Update.Name = %q, want %q", updated.Name, newName)
	}

	fetched, err := repo.FindByID(ctx, createdID)
	if err != nil {
		t.Fatalf("FindByID after Update: %v", err)
	}
	if fetched.Name != domain.RoleName(newName) {
		t.Errorf("FindByID.Name = %q after Update, want %q", fetched.Name, newName)
	}
}

func TestRoleRepository_UpdateTx_NotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)

	err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		_, err := repo.UpdateTx(ctx, tx, uuid.NewString(), "new-name")
		return err
	})
	if !errors.Is(err, repository.ErrRoleNotFound) {
		t.Fatalf("Update(missing id): want ErrRoleNotFound, got %v", err)
	}
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("Update(missing id): want errors.Is(_, ErrNotFound) true, got %v", err)
	}
}

func TestRoleRepository_UpdateTx_Duplicate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)

	nameA := "upd-dup-a-" + uuid.NewString()
	nameB := "upd-dup-b-" + uuid.NewString()
	roleAID := insertRole(t, ctx, nameA)
	insertRole(t, ctx, nameB)

	err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		_, err := repo.UpdateTx(ctx, tx, roleAID, domain.RoleName(nameB))
		return err
	})
	if !errors.Is(err, repository.ErrRoleDuplicate) {
		t.Fatalf("Update to duplicate name: want ErrRoleDuplicate, got %v", err)
	}
}

func TestRoleRepository_DeleteTx_Success(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)

	name := "delete-me-" + uuid.NewString()
	roleID := insertRole(t, ctx, name)

	if err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		return repo.DeleteTx(ctx, tx, roleID)
	}); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	_, err := repo.FindByID(ctx, roleID)
	if !errors.Is(err, repository.ErrRoleNotFound) {
		t.Fatalf("FindByID after Delete: want ErrRoleNotFound, got %v", err)
	}
}

func TestRoleRepository_DeleteTx_NotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)

	err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		return repo.DeleteTx(ctx, tx, uuid.NewString())
	})
	if !errors.Is(err, repository.ErrRoleNotFound) {
		t.Fatalf("Delete(missing id): want ErrRoleNotFound, got %v", err)
	}
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("Delete(missing id): want errors.Is(_, ErrNotFound) true, got %v", err)
	}
}

func TestRoleRepository_DeleteTx_CascadesUserRoles(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)
	userRoleRepo := repository.NewUserRoleRepository(testDB.GORM)

	name := "cascade-role-" + uuid.NewString()
	roleID := insertRole(t, ctx, name)
	userID := insertAuthUser(t, ctx)
	seedUserRole(t, ctx, userID, roleID)

	if err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		return repo.DeleteTx(ctx, tx, roleID)
	}); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	rolesByUser, err := userRoleRepo.ListByUserIDs(ctx, []string{userID})
	if err != nil {
		t.Fatalf("ListByUserIDs after cascaded Delete: %v", err)
	}
	roles := rolesByUser[userID]
	if len(roles) != 0 {
		t.Fatalf("ListByUserIDs len after cascaded Delete = %d, want 0", len(roles))
	}
}
