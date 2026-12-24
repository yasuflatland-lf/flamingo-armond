package repository_test

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"gorm.io/gorm"

	"backend/internal/database"
	"backend/internal/database/testsupport"
	"backend/internal/domain"
	"backend/internal/repository"
)

var (
	testDSN string
	testDB  *database.DB
)

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

// Both test packages share TestMain. Without Docker, DB-backed tests would dereference a nil testDB.
const dockerFreeTests = "^(TestBulkStatementChunk_|TestClassify|TestConstraintClassifiers_|TestCursorWhere_|" +
	"TestClampPageSize_|TestSearchLikePattern_|TestEmptyIDs_|TestEscapeLikePattern|TestFindRolesByIDs_|TestIncompressibleFront_|" +
	"TestCursorSpec_|TestPageSortKey_|TestPgInvalidTextRepresentation|" +
	"TestMasterCardgroupToDomain_|TestOrderClause_|TestPgConstraintViolation|" +
	"TestNewTxRunner_NilDB_ReturnsNil|" +
	"TestRefetchAfterUpdate|TestTextLengthViolationError_|" +
	"TestToDomainUserPreference_|TestUserCardFSRSToDomain_|TestZWJEmojiAtGraphemeCap_)"

func runTests(m *testing.M) int {
	ctx := context.Background()
	container, err := tcpostgres.Run(ctx,
		"postgres:17-alpine",
		tcpostgres.WithDatabase("flamingo_test"),
		tcpostgres.WithUsername("test"),
		tcpostgres.WithPassword("test"),
		// On macOS and Windows, the default wait can race with the Postgres restart during initialization.
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		if os.Getenv("CI") != "" {
			fmt.Fprintf(os.Stderr, "run container: %v\n", err)
			return 1
		}
		return runDockerFreeOnly(m, err)
	}
	defer func() {
		if err := testcontainers.TerminateContainer(container); err != nil {
			fmt.Fprintf(os.Stderr, "terminate container: %v\n", err)
		}
	}()

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintf(os.Stderr, "conn string: %v\n", err)
		return 1
	}
	if err := testsupport.BootstrapAuthSchema(ctx, dsn); err != nil {
		fmt.Fprintf(os.Stderr, "bootstrap auth schema: %v\n", err)
		return 1
	}
	if err := database.Migrate(dsn); err != nil {
		fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		return 1
	}

	// Tests that hold connections while waiting for another can deadlock if they exhaust the shared pool.
	// Run them serially and keep their total connection use within MaxConns.
	db, err := database.Open(ctx, database.Config{URL: dsn, MaxConns: 4})
	if err != nil {
		fmt.Fprintf(os.Stderr, "open db: %v\n", err)
		return 1
	}
	defer db.Close()

	testDSN = dsn
	testDB = db
	return m.Run()
}

// Test wrappers can hide the warning that the database suite never ran and report a false pass.
func runDockerFreeOnly(m *testing.M, cause error) int {
	fmt.Fprintf(os.Stderr,
		"repository: test container unavailable (%v)\nrepository: skipping the DB-backed suite; running only the Docker-free tests %s\n",
		cause, dockerFreeTests)
	// M.Run parses flags late enough to overwrite the filter unless we parse them first.
	// An explicit -run could select a test that dereferences a nil testDB.
	flag.Parse()
	if f := flag.Lookup("test.run"); f != nil && f.Value.String() != "" {
		fmt.Fprintf(os.Stderr,
			"repository: dropping the requested -run %q; it cannot be honoured without a database\n",
			f.Value.String())
	}
	if err := flag.Set("test.run", dockerFreeTests); err != nil {
		fmt.Fprintf(os.Stderr, "narrow test.run: %v\n", err)
		return 1
	}
	code := m.Run()
	fmt.Fprintf(os.Stderr,
		"repository: FAILING this package on purpose: the DB-backed suite never ran. Start the container runtime and re-run for real coverage.\n")
	if code == 0 {
		code = 1
	}
	return code
}

func insertAuthUser(t *testing.T, ctx context.Context) string {
	t.Helper()
	return insertAuthUserWithID(t, ctx, uuid.NewString())
}

func insertAuthUserWithID(t *testing.T, ctx context.Context, id string) string {
	t.Helper()
	sqlDB, err := testDB.GORM.DB()
	if err != nil {
		t.Fatalf("gorm.DB(): %v", err)
	}
	if _, err := sqlDB.ExecContext(ctx, `INSERT INTO auth.users (id, email) VALUES ($1, $2)`, id, fmt.Sprintf("%s@test", id)); err != nil {
		t.Fatalf("insert auth.users: %v", err)
	}
	return id
}

func sqlDBHandle(t *testing.T) *sql.DB {
	t.Helper()
	sqlDB, err := testDB.GORM.DB()
	if err != nil {
		t.Fatalf("gorm.DB(): %v", err)
	}
	return sqlDB
}

func userTimestamps(t *testing.T, ctx context.Context, id string) (created, updated time.Time) {
	t.Helper()
	if err := sqlDBHandle(t).QueryRowContext(ctx,
		`SELECT created_at, updated_at FROM public.users WHERE id = $1`, id).Scan(&created, &updated); err != nil {
		t.Fatalf("query user timestamps: %v", err)
	}
	return created, updated
}

func TestFindByID_Success(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	id := insertAuthUser(t, ctx)

	repo := repository.NewUserRepository(testDB.GORM)
	got, err := repo.FindByID(ctx, domain.UserID(id))
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if string(got.ID) != id {
		t.Fatalf("ID: got %q, want %q", got.ID, id)
	}
	if got.DisplayName != nil {
		t.Fatalf("DisplayName: want nil, got %v", *got.DisplayName)
	}
	if p := got.Bio.Ptr(); p != nil {
		t.Fatalf("Bio: want nil, got %q", *p)
	}
	if got.AvatarURL != nil {
		t.Fatalf("AvatarURL: want nil, got %v", *got.AvatarURL)
	}
	created, updated := userTimestamps(t, ctx, id)
	if created.IsZero() || updated.IsZero() {
		t.Fatalf("timestamps should be populated: created=%v updated=%v", created, updated)
	}
}

func TestAuthUserTriggerCreatesPublicUser(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	id := insertAuthUser(t, ctx)

	sqlDB := sqlDBHandle(t)
	var count int
	if err := sqlDB.QueryRowContext(ctx,
		`SELECT count(*) FROM public.users WHERE id = $1`, id).Scan(&count); err != nil {
		t.Fatalf("count public.users: %v", err)
	}
	if count != 1 {
		t.Fatalf("handle_new_user created %d public.users rows, want 1", count)
	}
}

func TestMigrationsExposeUsersRolesAndNoProfilesTable(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	sqlDB := sqlDBHandle(t)
	rows, err := sqlDB.QueryContext(ctx, `
        SELECT table_name
        FROM information_schema.tables
        WHERE table_schema = 'public' AND table_type = 'BASE TABLE'
    `)
	if err != nil {
		t.Fatalf("query public tables: %v", err)
	}
	defer rows.Close()

	got := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan table name: %v", err)
		}
		got[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate table names: %v", err)
	}

	for _, name := range []string{"users", "roles", "user_roles", "schema_migrations"} {
		if !got[name] {
			t.Fatalf("expected public.%s table after migrations; got %v", name, got)
		}
	}
	if got["profiles"] {
		t.Fatalf("public.profiles should not exist after migrations; got %v", got)
	}
}

func TestFindByID_NotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewUserRepository(testDB.GORM)
	_, err := repo.FindByID(ctx, domain.UserID(uuid.NewString()))
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestUpdate_Success_DisplayNameOnly(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	id := insertAuthUser(t, ctx)
	repo := repository.NewUserRepository(testDB.GORM)

	beforeCreated, beforeUpdated := userTimestamps(t, ctx, id)
	// The trigger needs a later now() than the created_at default.
	time.Sleep(5 * time.Millisecond)

	name := domain.DisplayName("Alice")
	got, err := repo.Update(ctx, domain.UserID(id), repository.UserUpdate{DisplayName: &name})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got.DisplayName == nil || *got.DisplayName != name {
		t.Fatalf("DisplayName: got %v, want %q", got.DisplayName, name)
	}
	if p := got.Bio.Ptr(); p != nil {
		t.Fatalf("Bio: want nil, got %q", *p)
	}
	if got.AvatarURL != nil {
		t.Fatalf("AvatarURL should remain nil, got %v", *got.AvatarURL)
	}
	afterCreated, afterUpdated := userTimestamps(t, ctx, id)
	if !afterUpdated.After(beforeUpdated) {
		t.Fatalf("UpdatedAt should advance: before=%v after=%v", beforeUpdated, afterUpdated)
	}
	if !afterCreated.Equal(beforeCreated) {
		t.Fatalf("CreatedAt should be stable: before=%v after=%v", beforeCreated, afterCreated)
	}
}

func TestUpdate_PartialBioOnly(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	id := insertAuthUser(t, ctx)
	repo := repository.NewUserRepository(testDB.GORM)

	name := domain.DisplayName("Bob")
	if _, err := repo.Update(ctx, domain.UserID(id), repository.UserUpdate{DisplayName: &name}); err != nil {
		t.Fatalf("seed Update: %v", err)
	}

	bio := "hello world"
	got, err := repo.Update(ctx, domain.UserID(id), repository.UserUpdate{Bio: domain.BioFromPtr(&bio)})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if p := got.Bio.Ptr(); p == nil {
		t.Fatalf("Bio: got nil, want %q", bio)
	} else if *p != bio {
		t.Fatalf("Bio: got %q, want %q", *p, bio)
	}
	if got.DisplayName == nil || *got.DisplayName != name {
		t.Fatalf("DisplayName should remain %q, got %v", name, got.DisplayName)
	}
}

func TestUpdate_NotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewUserRepository(testDB.GORM)
	name := domain.DisplayName("nobody")
	_, err := repo.Update(ctx, domain.UserID(uuid.NewString()), repository.UserUpdate{DisplayName: &name})
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestUpdate_EmptyStringClearsField(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	id := insertAuthUser(t, ctx)
	repo := repository.NewUserRepository(testDB.GORM)

	name := domain.DisplayName("x")
	if _, err := repo.Update(ctx, domain.UserID(id), repository.UserUpdate{DisplayName: &name}); err != nil {
		t.Fatalf("seed Update: %v", err)
	}

	empty := domain.DisplayName("")
	got, err := repo.Update(ctx, domain.UserID(id), repository.UserUpdate{DisplayName: &empty})
	if err != nil {
		t.Fatalf("Update (clear): %v", err)
	}
	if got.DisplayName == nil {
		t.Fatalf("DisplayName should be non-nil empty string, got nil")
	}
	if *got.DisplayName != "" {
		t.Fatalf("DisplayName: got %q, want empty", *got.DisplayName)
	}
}

func TestUser_OnDeleteCascade(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	id := insertAuthUser(t, ctx)
	repo := repository.NewUserRepository(testDB.GORM)

	if _, err := repo.FindByID(ctx, domain.UserID(id)); err != nil {
		t.Fatalf("precondition FindByID: %v", err)
	}

	sqlDB := sqlDBHandle(t)
	if _, err := sqlDB.ExecContext(ctx, `DELETE FROM auth.users WHERE id = $1`, id); err != nil {
		t.Fatalf("delete auth.users: %v", err)
	}

	if _, err := repo.FindByID(ctx, domain.UserID(id)); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("want ErrNotFound after cascade, got %v", err)
	}
}

func deleteAuthUserInTx(ctx context.Context, repo repository.UserRepository, id string) error {
	return testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.DeleteAuthUserTx(ctx, repository.NewTxForTest(tx), domain.UserID(id))
	})
}

func TestDeleteAuthUserTx_Success(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	id := insertAuthUser(t, ctx)
	repo := repository.NewUserRepository(testDB.GORM)

	if _, err := repo.FindByID(ctx, domain.UserID(id)); err != nil {
		t.Fatalf("precondition FindByID: %v", err)
	}
	if err := deleteAuthUserInTx(ctx, repo, id); err != nil {
		t.Fatalf("DeleteAuthUserTx: %v", err)
	}
	if _, err := repo.FindByID(ctx, domain.UserID(id)); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("want ErrNotFound after delete, got %v", err)
	}
}

func TestAuthUserExists(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	id := insertAuthUser(t, ctx)
	repo := repository.NewUserRepository(testDB.GORM)

	exists, err := repo.AuthUserExists(ctx, domain.UserID(id))
	if err != nil {
		t.Fatalf("AuthUserExists: %v", err)
	}
	if !exists {
		t.Fatal("AuthUserExists: want true for a live auth user, got false")
	}

	if err := deleteAuthUserInTx(ctx, repo, id); err != nil {
		t.Fatalf("DeleteAuthUserTx: %v", err)
	}

	exists, err = repo.AuthUserExists(ctx, domain.UserID(id))
	if err != nil {
		t.Fatalf("AuthUserExists after delete: %v", err)
	}
	if exists {
		t.Fatal("AuthUserExists: want false after the auth row is deleted, got true")
	}
}

func TestDeleteAuthUserTx_NotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewUserRepository(testDB.GORM)

	if err := deleteAuthUserInTx(ctx, repo, uuid.NewString()); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("want ErrNotFound for missing auth user, got %v", err)
	}
}

func TestDeleteAuthUserTx_CascadesOwnedCardgroup(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	id := insertAuthUser(t, ctx)
	repo := repository.NewUserRepository(testDB.GORM)
	sqlDB := sqlDBHandle(t)

	cgID := uuid.NewString()
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO cardgroups (id, owner_id, name) VALUES ($1, $2, $3)`,
		cgID, id, "to-be-cascaded"); err != nil {
		t.Fatalf("insert cardgroup: %v", err)
	}

	if err := deleteAuthUserInTx(ctx, repo, id); err != nil {
		t.Fatalf("DeleteAuthUserTx: %v", err)
	}

	var count int
	if err := sqlDB.QueryRowContext(ctx, `SELECT count(*) FROM cardgroups WHERE id = $1`, cgID).Scan(&count); err != nil {
		t.Fatalf("count cardgroups: %v", err)
	}
	if count != 0 {
		t.Fatalf("cardgroup row should be cascade-deleted, got count=%d", count)
	}
}

func TestUpdate_EmptyPatchReturnsCurrentRow(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	id := insertAuthUser(t, ctx)

	repo := repository.NewUserRepository(testDB.GORM)

	before, err := repo.FindByID(ctx, domain.UserID(id))
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	_, beforeUpdated := userTimestamps(t, ctx, id)

	after, err := repo.Update(ctx, domain.UserID(id), repository.UserUpdate{})
	if err != nil {
		t.Fatalf("Update with empty patch: %v", err)
	}
	_, afterUpdated := userTimestamps(t, ctx, id)
	if !afterUpdated.Equal(beforeUpdated) {
		t.Errorf("empty patch should not bump updated_at; before=%v after=%v", beforeUpdated, afterUpdated)
	}
	if after.ID != before.ID {
		t.Errorf("ID mismatch")
	}
	if after.Version != before.Version {
		t.Errorf("empty patch changed version from %d to %d", before.Version, after.Version)
	}
}

func TestUpdateTxVersioned_EmptyPatchIncrementsVersion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	id := insertAuthUser(t, ctx)
	repo := repository.NewUserRepository(testDB.GORM)

	before, err := repo.FindByID(ctx, domain.UserID(id))
	if err != nil {
		t.Fatalf("FindByID (before): %v", err)
	}
	if before.Version != 0 {
		t.Fatalf("initial Version = %d, want 0", before.Version)
	}
	_, beforeUpdated := userTimestamps(t, ctx, id)
	time.Sleep(5 * time.Millisecond)

	err = testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.UpdateTxVersioned(ctx, repository.NewTxForTest(tx), domain.UserID(id), repository.UserUpdate{}, 0)
	})
	if err != nil {
		t.Fatalf("UpdateTxVersioned: %v", err)
	}

	after, err := repo.FindByID(ctx, domain.UserID(id))
	if err != nil {
		t.Fatalf("FindByID (after): %v", err)
	}
	if after.Version != 1 {
		t.Fatalf("Version = %d, want 1", after.Version)
	}
	_, afterUpdated := userTimestamps(t, ctx, id)
	if !afterUpdated.After(beforeUpdated) {
		t.Fatalf("UpdatedAt should advance on empty versioned update: before=%v after=%v", beforeUpdated, afterUpdated)
	}
}

func TestUpdateTxVersioned_StaleVersionReturnsConcurrentUpdate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	id := insertAuthUser(t, ctx)
	repo := repository.NewUserRepository(testDB.GORM)

	firstName := domain.DisplayName("first")
	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.UpdateTxVersioned(ctx, repository.NewTxForTest(tx), domain.UserID(id), repository.UserUpdate{DisplayName: &firstName}, 0)
	})
	if err != nil {
		t.Fatalf("UpdateTxVersioned (first): %v", err)
	}

	staleName := domain.DisplayName("stale")
	err = testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.UpdateTxVersioned(ctx, repository.NewTxForTest(tx), domain.UserID(id), repository.UserUpdate{DisplayName: &staleName}, 0)
	})
	if !errors.Is(err, repository.ErrConcurrentUpdate) {
		t.Fatalf("UpdateTxVersioned stale: want ErrConcurrentUpdate, got %v", err)
	}

	got, err := repo.FindByID(ctx, domain.UserID(id))
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if got.Version != 1 {
		t.Fatalf("Version after stale update = %d, want 1", got.Version)
	}
	if got.DisplayName == nil || *got.DisplayName != firstName {
		t.Fatalf("DisplayName after stale update = %v, want %q", got.DisplayName, firstName)
	}
}

func TestUpdateTxVersioned_NotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewUserRepository(testDB.GORM)

	name := domain.DisplayName("nobody")
	missing := uuid.NewString()
	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.UpdateTxVersioned(ctx, repository.NewTxForTest(tx), domain.UserID(missing), repository.UserUpdate{DisplayName: &name}, 0)
	})
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("UpdateTxVersioned(missing): want ErrNotFound, got %v", err)
	}
}

func TestUserRepository_Update_BumpsVersion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	id := insertAuthUser(t, ctx)
	repo := repository.NewUserRepository(testDB.GORM)

	before, err := repo.FindByID(ctx, domain.UserID(id))
	if err != nil {
		t.Fatalf("FindByID (before): %v", err)
	}
	if before.Version != 0 {
		t.Fatalf("initial Version = %d, want 0", before.Version)
	}

	first := domain.DisplayName("first")
	got, err := repo.Update(ctx, domain.UserID(id), repository.UserUpdate{DisplayName: &first})
	if err != nil {
		t.Fatalf("Update (first): %v", err)
	}
	if got.Version != 1 {
		t.Fatalf("Version after first Update = %d, want 1", got.Version)
	}

	second := domain.DisplayName("second")
	got, err = repo.Update(ctx, domain.UserID(id), repository.UserUpdate{DisplayName: &second})
	if err != nil {
		t.Fatalf("Update (second): %v", err)
	}
	if got.Version != 2 {
		t.Fatalf("Version after second Update = %d, want 2", got.Version)
	}

	reread, err := repo.FindByID(ctx, domain.UserID(id))
	if err != nil {
		t.Fatalf("FindByID (after): %v", err)
	}
	if reread.Version != 2 {
		t.Fatalf("re-read Version = %d, want 2", reread.Version)
	}
}

func TestUserRepository_SelfUpdateInvalidatesStaleAdminVersion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	id := insertAuthUser(t, ctx)
	repo := repository.NewUserRepository(testDB.GORM)

	before, err := repo.FindByID(ctx, domain.UserID(id))
	if err != nil {
		t.Fatalf("FindByID (before): %v", err)
	}
	if before.Version != 0 {
		t.Fatalf("initial Version = %d, want 0", before.Version)
	}

	self := domain.DisplayName("self")
	if _, err := repo.Update(ctx, domain.UserID(id), repository.UserUpdate{DisplayName: &self}); err != nil {
		t.Fatalf("Update (self): %v", err)
	}

	stale := domain.DisplayName("admin-stale")
	err = testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.UpdateTxVersioned(ctx, repository.NewTxForTest(tx), domain.UserID(id), repository.UserUpdate{DisplayName: &stale}, before.Version)
	})
	if !errors.Is(err, repository.ErrConcurrentUpdate) {
		t.Fatalf("UpdateTxVersioned (stale admin): want ErrConcurrentUpdate, got %v", err)
	}

	got, err := repo.FindByID(ctx, domain.UserID(id))
	if err != nil {
		t.Fatalf("FindByID (after): %v", err)
	}
	if got.DisplayName == nil || *got.DisplayName != self {
		t.Fatalf("DisplayName = %v, want %q", got.DisplayName, self)
	}
	if got.Version != 1 {
		t.Fatalf("Version = %d, want 1", got.Version)
	}
}

func TestUserRoleRepository_HasRole(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	userID := insertAuthUser(t, ctx)

	adminID := roleIDByName(t, ctx, "admin")

	userRoleRepo := repository.NewUserRoleRepository(testDB.GORM)
	hasRole, err := userRoleRepo.HasRole(ctx, domain.UserID(userID), "admin")
	if err != nil {
		t.Fatalf("HasRole before insert: %v", err)
	}
	if hasRole {
		t.Fatal("new user should not have admin role")
	}

	sqlDB := sqlDBHandle(t)
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO public.user_roles (user_id, role_id) VALUES ($1, $2)`, userID, adminID); err != nil {
		t.Fatalf("insert user_roles: %v", err)
	}

	hasRole, err = userRoleRepo.HasRole(ctx, domain.UserID(userID), "admin")
	if err != nil {
		t.Fatalf("HasRole after insert: %v", err)
	}
	if !hasRole {
		t.Fatal("expected user to have admin role")
	}
}

func TestUserRepo_LastSignInByUserIDs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewUserRepository(testDB.GORM)
	sqlDB := sqlDBHandle(t)

	withTS := uuid.NewString()
	ts := time.Date(2026, 6, 15, 10, 30, 0, 0, time.UTC)
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO auth.users (id, email, last_sign_in_at) VALUES ($1, $2, $3)`,
		withTS, fmt.Sprintf("%s@test", withTS), ts); err != nil {
		t.Fatalf("insert withTS: %v", err)
	}

	noTS := insertAuthUser(t, ctx)
	unknown := uuid.NewString()

	got, err := repo.LastSignInByUserIDs(ctx, []string{withTS, noTS, unknown})
	if err != nil {
		t.Fatalf("LastSignInByUserIDs: %v", err)
	}

	if got[withTS] == nil || !got[withTS].Equal(ts) {
		t.Errorf("withTS = %v, want %v", got[withTS], ts)
	}
	if v, ok := got[noTS]; !ok || v != nil {
		t.Errorf("noTS = (%v, ok=%v), want (nil, ok=true)", v, ok)
	}
	if _, ok := got[unknown]; ok {
		t.Errorf("unknown id should be absent from the map, but it was present")
	}

	empty, err := repo.LastSignInByUserIDs(ctx, nil)
	if err != nil {
		t.Fatalf("empty ids: %v", err)
	}
	if len(empty) != 0 {
		t.Errorf("empty ids returned %d entries, want 0", len(empty))
	}
}
