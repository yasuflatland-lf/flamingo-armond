package repository_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"backend/internal/repository"
)

func insertRole(t *testing.T, ctx context.Context, name string) string {
	t.Helper()
	role := newTestRole(t, name)
	repo := repository.NewRoleRepository(testDB.GORM)
	err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
		return repo.CreateTx(ctx, tx, role)
	})
	if errors.Is(err, repository.ErrRoleDuplicate) {
		return roleIDByName(t, ctx, name)
	}
	if err != nil {
		t.Fatalf("insertRole %q: %v", name, err)
	}
	return role.ID
}

func TestUserRoleRepository_SetUserRolesTx_ReplacesRoleSet(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	userID := insertAuthUser(t, ctx)
	repo := repository.NewUserRoleRepository(testDB.GORM)

	adminID := insertRole(t, ctx, "admin")
	generalID := insertRole(t, ctx, "general")
	reviewerID := insertRole(t, ctx, "reviewer")

	for _, roleID := range []string{adminID, generalID} {
		seedUserRole(t, ctx, userID, roleID)
	}

	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.SetUserRolesTx(ctx, repository.NewTxForTest(tx), userID, []string{generalID, reviewerID})
	})
	if err != nil {
		t.Fatalf("SetUserRolesTx: %v", err)
	}

	assertUserRoleIDs(t, ctx, repo, userID, []string{generalID, reviewerID})
}

func TestUserRoleRepository_SetUserRolesTx_EmptyTargetClearsAllRoles(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	userID := insertAuthUser(t, ctx)
	repo := repository.NewUserRoleRepository(testDB.GORM)

	adminID := insertRole(t, ctx, "admin")
	generalID := insertRole(t, ctx, "general")
	for _, roleID := range []string{adminID, generalID} {
		seedUserRole(t, ctx, userID, roleID)
	}

	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.SetUserRolesTx(ctx, repository.NewTxForTest(tx), userID, nil)
	})
	if err != nil {
		t.Fatalf("SetUserRolesTx(empty): %v", err)
	}

	assertUserRoleIDs(t, ctx, repo, userID, nil)
}

func TestUserRoleRepository_SetUserRolesTx_IdempotentSameSet(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	userID := insertAuthUser(t, ctx)
	repo := repository.NewUserRoleRepository(testDB.GORM)

	adminID := insertRole(t, ctx, "admin")
	generalID := insertRole(t, ctx, "general")

	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.SetUserRolesTx(ctx, repository.NewTxForTest(tx), userID, []string{adminID, generalID})
	})
	if err != nil {
		t.Fatalf("SetUserRolesTx(first): %v", err)
	}
	err = testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.SetUserRolesTx(ctx, repository.NewTxForTest(tx), userID, []string{generalID, adminID})
	})
	if err != nil {
		t.Fatalf("SetUserRolesTx(second): %v", err)
	}

	assertUserRoleIDs(t, ctx, repo, userID, []string{adminID, generalID})
}

func TestUserRoleRepository_SetUserRolesTx_UserNotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewUserRoleRepository(testDB.GORM)
	adminID := insertRole(t, ctx, "admin")
	missingUser := uuid.NewString()

	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.SetUserRolesTx(ctx, repository.NewTxForTest(tx), missingUser, []string{adminID})
	})
	if !errors.Is(err, repository.ErrUserNotFound) {
		t.Fatalf("SetUserRolesTx(missing user): want ErrUserNotFound, got %v", err)
	}
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("SetUserRolesTx(missing user): want ErrNotFound, got %v", err)
	}
	if errors.Is(err, repository.ErrRoleNotFound) {
		t.Fatalf("missing-user error must not match ErrRoleNotFound, got %v", err)
	}
}

func TestUserRoleRepository_SetUserRolesTx_RoleNotFoundKeepsExistingRoles(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	userID := insertAuthUser(t, ctx)
	repo := repository.NewUserRoleRepository(testDB.GORM)

	adminID := insertRole(t, ctx, "admin")
	seedUserRole(t, ctx, userID, adminID)

	missingRole := uuid.NewString()
	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.SetUserRolesTx(ctx, repository.NewTxForTest(tx), userID, []string{missingRole})
	})
	if !errors.Is(err, repository.ErrRoleNotFound) {
		t.Fatalf("SetUserRolesTx(missing role): want ErrRoleNotFound, got %v", err)
	}
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("SetUserRolesTx(missing role): want ErrNotFound, got %v", err)
	}
	if errors.Is(err, repository.ErrUserNotFound) {
		t.Fatalf("missing-role error must not match ErrUserNotFound, got %v", err)
	}

	assertUserRoleIDs(t, ctx, repo, userID, []string{adminID})
}

func TestUserRoleRepository_SetUserRolesTx_MalformedRoleID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	userID := insertAuthUser(t, ctx)
	repo := repository.NewUserRoleRepository(testDB.GORM)

	generalID := insertRole(t, ctx, "general")
	seedUserRole(t, ctx, userID, generalID)
	adminID := insertRole(t, ctx, "admin")

	for _, malformed := range []string{"not-a-uuid", "urn:uuid:" + adminID} {
		err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			return repo.SetUserRolesTx(ctx, repository.NewTxForTest(tx), userID, []string{adminID, malformed})
		})
		if !errors.Is(err, repository.ErrRoleNotFound) {
			t.Fatalf("SetUserRolesTx(%q): want ErrRoleNotFound, got %v", malformed, err)
		}

		assertUserRoleIDs(t, ctx, repo, userID, []string{generalID})
	}
}

func TestUserRoleRepository_SetUserRolesTx_DuplicateRoleIDs_InsertOnce(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	userID := insertAuthUser(t, ctx)
	repo := repository.NewUserRoleRepository(testDB.GORM)

	adminID := insertRole(t, ctx, "admin")
	generalID := insertRole(t, ctx, "general")

	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.SetUserRolesTx(ctx, repository.NewTxForTest(tx), userID, []string{adminID, adminID, generalID, adminID})
	})
	if err != nil {
		t.Fatalf("SetUserRolesTx(duplicates of existing roles): %v", err)
	}

	assertUserRoleIDs(t, ctx, repo, userID, []string{adminID, generalID})

	missingRole := uuid.NewString()
	err = testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.SetUserRolesTx(ctx, repository.NewTxForTest(tx), userID, []string{adminID, missingRole, adminID})
	})
	if !errors.Is(err, repository.ErrRoleNotFound) {
		t.Fatalf("SetUserRolesTx(dup + missing): want ErrRoleNotFound, got %v", err)
	}
}

func assertUserRoleIDs(
	t *testing.T,
	ctx context.Context,
	repo repository.UserRoleRepository,
	userID string,
	want []string,
) {
	t.Helper()
	rolesByUser, err := repo.ListByUserIDs(ctx, []string{userID})
	if err != nil {
		t.Fatalf("ListByUserIDs: %v", err)
	}
	roles := rolesByUser[userID]
	got := make(map[string]bool, len(roles))
	for _, role := range roles {
		got[role.ID] = true
	}
	if len(got) != len(want) {
		t.Fatalf("role IDs len = %d, want %d (got=%v want=%v)", len(got), len(want), got, want)
	}
	for _, roleID := range want {
		if !got[roleID] {
			t.Fatalf("missing role ID %q in got=%v", roleID, got)
		}
	}
}

func TestRoleRepository_ListAll_NameAscOrder(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)

	_ = insertRole(t, ctx, "admin")
	_ = insertRole(t, ctx, "general")
	_ = insertRole(t, ctx, "zzz-test-sorter")

	roles, err := repo.ListAll(ctx)
	if err != nil {
		t.Fatalf("ListAll: %v", err)
	}
	if roles == nil {
		t.Fatal("ListAll returned nil, want non-nil slice")
	}
	if len(roles) < 2 {
		t.Fatalf("ListAll len = %d, want >= 2", len(roles))
	}
	for i := 1; i < len(roles); i++ {
		if roles[i].Name < roles[i-1].Name {
			t.Errorf("ListAll not sorted ASC at [%d]: %q > %q", i, roles[i-1].Name, roles[i].Name)
		}
	}
}

// The shared database always contains seed roles, so this test cannot cover an empty table.
func TestRoleRepository_ListAll_EmptySliceNotNil(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewRoleRepository(testDB.GORM)

	roles, err := repo.ListAll(ctx)
	if err != nil {
		t.Fatalf("ListAll: %v", err)
	}
	if roles == nil {
		t.Fatal("ListAll returned nil; want non-nil slice (empty or populated)")
	}
}

func TestUserRoleRepository_ListByUserIDs_MultipleUsers_NameAsc(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewUserRoleRepository(testDB.GORM)

	userA := insertAuthUser(t, ctx)
	userB := insertAuthUser(t, ctx)
	userC := insertAuthUser(t, ctx)

	adminID := insertRole(t, ctx, "admin")
	generalID := insertRole(t, ctx, "general")
	reviewerID := insertRole(t, ctx, "reviewer")

	for _, uid := range []string{userA, userB, userC} {
		for _, rid := range []string{reviewerID, adminID} {
			seedUserRole(t, ctx, uid, rid)
		}
	}
	seedUserRole(t, ctx, userC, generalID)

	result, err := repo.ListByUserIDs(ctx, []string{userA, userB, userC})
	if err != nil {
		t.Fatalf("ListByUserIDs: unexpected error: %v", err)
	}

	rolesA := result[userA]
	if len(rolesA) != 2 {
		t.Fatalf("userA: expected 2 roles, got %d", len(rolesA))
	}
	if rolesA[0].Name != "admin" || rolesA[1].Name != "reviewer" {
		t.Fatalf("userA roles not sorted ASC: %v", rolesA)
	}

	rolesB := result[userB]
	if len(rolesB) != 2 {
		t.Fatalf("userB: expected 2 roles, got %d", len(rolesB))
	}
	if rolesB[0].Name != "admin" || rolesB[1].Name != "reviewer" {
		t.Fatalf("userB roles not sorted ASC: %v", rolesB)
	}

	rolesC := result[userC]
	if len(rolesC) != 3 {
		t.Fatalf("userC: expected 3 roles, got %d", len(rolesC))
	}
	if rolesC[0].Name != "admin" || rolesC[1].Name != "general" || rolesC[2].Name != "reviewer" {
		t.Fatalf("userC roles not sorted ASC: %v", rolesC)
	}
}

func TestUserRoleRepository_ListByUserIDs_UnknownUserAbsentFromMap(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewUserRoleRepository(testDB.GORM)

	knownUser := insertAuthUser(t, ctx)
	unknownUser := uuid.NewString()

	adminID := insertRole(t, ctx, "admin")
	seedUserRole(t, ctx, knownUser, adminID)

	result, err := repo.ListByUserIDs(ctx, []string{knownUser, unknownUser})
	if err != nil {
		t.Fatalf("ListByUserIDs: unexpected error: %v", err)
	}

	if _, present := result[unknownUser]; present {
		t.Fatalf("unknown user %q must not appear in the result map", unknownUser)
	}
	rolesKnown := result[knownUser]
	if len(rolesKnown) != 1 {
		t.Fatalf("known user: expected 1 role, got %d", len(rolesKnown))
	}
	if rolesKnown[0].Name != "admin" {
		t.Fatalf("known user role name = %q, want admin", rolesKnown[0].Name)
	}
}
