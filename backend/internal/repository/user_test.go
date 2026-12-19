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
	"backend/internal/repository"
)

var (
	testDSN string
	testDB  *database.DB
)

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

// dockerFreeTests names the tests in this directory that are known to need no
// database. Both `package repository` (white-box mapper and classifier tests)
// and `package repository_test` files compile into one test binary with one
// TestMain, so a Docker outage takes the whole directory down unless the run is
// narrowed to this set. Narrowing rather than skipping is what the degradation
// needs: every other test dereferences the package-level testDB, so leaving them
// enabled would nil-panic instead of skipping. Add a new Docker-free test's name
// here, or it will not run when Docker is unavailable.
const dockerFreeTests = "^(TestBulkStatementChunk_|TestClassify|TestCursorWhere_|" +
	"TestDomainRejectsOverCapEmoji|TestEscapeLikePattern|TestFindRolesByIDs_|TestIncompressibleFront_|" +
	"TestMasterCardgroupToDomain_|TestOrderClause_|TestPgConstraintViolation|TestRefetchAfterUpdate|TestTextLengthViolationError_|" +
	"TestToDomainUserPreference_|TestUserCardFSRSToDomain_|TestZWJEmojiAtGraphemeCap_)"

func runTests(m *testing.M) int {
	ctx := context.Background()
	container, err := tcpostgres.Run(ctx,
		"postgres:15-alpine",
		tcpostgres.WithDatabase("flamingo_test"),
		tcpostgres.WithUsername("test"),
		tcpostgres.WithPassword("test"),
		// Required on macOS/Windows; the default wait is racy against postgres's
		// init-time restart and causes "connection reset by peer" on first connect.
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

	// This pool is shared by every test in the package. Tests holding connections while waiting
	// for another, such as lock-race tests polling pg_locks or pg_blocking_pids, must not run
	// in parallel and must need at most MaxConns connections in total; otherwise parallel peers
	// can exhaust the pool and deadlock.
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

// runDockerFreeOnly degrades a local run whose container runtime is unreachable:
// the DB-backed suite is dropped and only dockerFreeTests execute, so a
// contributor without Docker still sees per-test results for the pure mappers
// and classifiers instead of one opaque bootstrap failure. The exit code stays
// non-zero regardless, because a container that will not start is never a pass:
// an image-pull failure, a port conflict or a dead daemon would otherwise print
// `ok` while the other ~280 tests never ran, and the banner below is the only
// contrary signal — one that any summarizing test wrapper strips. CI keeps the
// hard failure above so it never spends time on a degraded run at all.
func runDockerFreeOnly(m *testing.M, cause error) int {
	fmt.Fprintf(os.Stderr,
		"repository: test container unavailable (%v)\nrepository: skipping the DB-backed suite; running only the Docker-free tests %s\n",
		cause, dockerFreeTests)
	// testing registers its flags before TestMain runs but parses them inside
	// m.Run, so the value has to be parsed here for the override to stick.
	// The override is unconditional: honouring an explicit -run that names a
	// DB-backed test would nil-dereference testDB rather than skip. Announce the
	// replacement so a developer whose -run was dropped cannot read the surviving
	// results as an answer about the test they actually asked for.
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

// insertAuthUser inserts a fresh row in auth.users so the trigger creates a
// user. Returns the new user id (string uuid).
func insertAuthUser(t *testing.T, ctx context.Context) string {
	t.Helper()
	id := uuid.NewString()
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

// userTimestamps reads users.created_at and users.updated_at, which the
// domain type does not carry.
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
	got, err := repo.FindByID(ctx, id)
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
	_, err := repo.FindByID(ctx, uuid.NewString())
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
	// Ensure now() advances past the created_at default when the trigger fires.
	time.Sleep(5 * time.Millisecond)

	name := "Alice"
	got, err := repo.Update(ctx, id, repository.UserUpdate{DisplayName: &name})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got.DisplayName == nil || string(*got.DisplayName) != name {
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

	name := "Bob"
	if _, err := repo.Update(ctx, id, repository.UserUpdate{DisplayName: &name}); err != nil {
		t.Fatalf("seed Update: %v", err)
	}

	bio := "hello world"
	got, err := repo.Update(ctx, id, repository.UserUpdate{Bio: &bio})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if p := got.Bio.Ptr(); p == nil {
		t.Fatalf("Bio: got nil, want %q", bio)
	} else if *p != bio {
		t.Fatalf("Bio: got %q, want %q", *p, bio)
	}
	if got.DisplayName == nil || string(*got.DisplayName) != name {
		t.Fatalf("DisplayName should remain %q, got %v", name, got.DisplayName)
	}
}

func TestUpdate_NotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewUserRepository(testDB.GORM)
	name := "nobody"
	_, err := repo.Update(ctx, uuid.NewString(), repository.UserUpdate{DisplayName: &name})
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestUpdate_EmptyStringClearsField(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	id := insertAuthUser(t, ctx)
	repo := repository.NewUserRepository(testDB.GORM)

	name := "x"
	if _, err := repo.Update(ctx, id, repository.UserUpdate{DisplayName: &name}); err != nil {
		t.Fatalf("seed Update: %v", err)
	}

	empty := ""
	got, err := repo.Update(ctx, id, repository.UserUpdate{DisplayName: &empty})
	if err != nil {
		t.Fatalf("Update (clear): %v", err)
	}
	// Cleared field persists as empty string, not NULL — the pointer stays
	// non-nil and dereferences to "".
	if got.DisplayName == nil {
		t.Fatalf("DisplayName should be non-nil empty string, got nil")
	}
	if string(*got.DisplayName) != "" {
		t.Fatalf("DisplayName: got %q, want empty", *got.DisplayName)
	}
}

func TestUser_OnDeleteCascade(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	id := insertAuthUser(t, ctx)
	repo := repository.NewUserRepository(testDB.GORM)

	if _, err := repo.FindByID(ctx, id); err != nil {
		t.Fatalf("precondition FindByID: %v", err)
	}

	sqlDB := sqlDBHandle(t)
	if _, err := sqlDB.ExecContext(ctx, `DELETE FROM auth.users WHERE id = $1`, id); err != nil {
		t.Fatalf("delete auth.users: %v", err)
	}

	if _, err := repo.FindByID(ctx, id); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("want ErrNotFound after cascade, got %v", err)
	}
}

// deleteAuthUserInTx runs DeleteAuthUserTx inside a real transaction, mirroring
// the usecase-layer call shape (guard + delete under one advisory lock). The
// sentinel returned by the repository must survive the transaction boundary, so
// the closure's error is returned verbatim.
func deleteAuthUserInTx(ctx context.Context, repo repository.UserRepository, id string) error {
	return testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.DeleteAuthUserTx(ctx, tx, id)
	})
}

func TestDeleteAuthUserTx_Success(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	id := insertAuthUser(t, ctx)
	repo := repository.NewUserRepository(testDB.GORM)

	if _, err := repo.FindByID(ctx, id); err != nil {
		t.Fatalf("precondition FindByID: %v", err)
	}
	if err := deleteAuthUserInTx(ctx, repo, id); err != nil {
		t.Fatalf("DeleteAuthUserTx: %v", err)
	}
	if _, err := repo.FindByID(ctx, id); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("want ErrNotFound after delete, got %v", err)
	}
}

// TestAuthUserExists covers both arms of the existence probe Me uses to tell a
// deleted account apart from an unprovisioned public.users row.
func TestAuthUserExists(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	id := insertAuthUser(t, ctx)
	repo := repository.NewUserRepository(testDB.GORM)

	exists, err := repo.AuthUserExists(ctx, id)
	if err != nil {
		t.Fatalf("AuthUserExists: %v", err)
	}
	if !exists {
		t.Fatal("AuthUserExists: want true for a live auth user, got false")
	}

	if err := deleteAuthUserInTx(ctx, repo, id); err != nil {
		t.Fatalf("DeleteAuthUserTx: %v", err)
	}

	exists, err = repo.AuthUserExists(ctx, id)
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

// TestDeleteAuthUserTx_CascadesOwnedCardgroup proves DeleteAuthUserTx (not a raw
// SQL statement) drives the ON DELETE CASCADE chain down to a user-owned
// cardgroup row.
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

	// 1) Fetch the row and record the baseline.
	before, err := repo.FindByID(ctx, id)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	_, beforeUpdated := userTimestamps(t, ctx, id)

	// 2) Empty patch must not touch the DB, so updated_at stays the same.
	after, err := repo.Update(ctx, id, repository.UserUpdate{})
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
}

func TestUpdateTxVersioned_EmptyPatchIncrementsVersion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	id := insertAuthUser(t, ctx)
	repo := repository.NewUserRepository(testDB.GORM)

	before, err := repo.FindByID(ctx, id)
	if err != nil {
		t.Fatalf("FindByID (before): %v", err)
	}
	if before.Version != 0 {
		t.Fatalf("initial Version = %d, want 0", before.Version)
	}
	_, beforeUpdated := userTimestamps(t, ctx, id)
	time.Sleep(5 * time.Millisecond)

	err = testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.UpdateTxVersioned(ctx, tx, id, repository.UserUpdate{}, 0)
	})
	if err != nil {
		t.Fatalf("UpdateTxVersioned: %v", err)
	}

	after, err := repo.FindByID(ctx, id)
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

	firstName := "first"
	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.UpdateTxVersioned(ctx, tx, id, repository.UserUpdate{DisplayName: &firstName}, 0)
	})
	if err != nil {
		t.Fatalf("UpdateTxVersioned (first): %v", err)
	}

	staleName := "stale"
	err = testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.UpdateTxVersioned(ctx, tx, id, repository.UserUpdate{DisplayName: &staleName}, 0)
	})
	if !errors.Is(err, repository.ErrConcurrentUpdate) {
		t.Fatalf("UpdateTxVersioned stale: want ErrConcurrentUpdate, got %v", err)
	}

	got, err := repo.FindByID(ctx, id)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if got.Version != 1 {
		t.Fatalf("Version after stale update = %d, want 1", got.Version)
	}
	if got.DisplayName == nil || string(*got.DisplayName) != firstName {
		t.Fatalf("DisplayName after stale update = %v, want %q", got.DisplayName, firstName)
	}
}

func TestUpdateTxVersioned_NotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewUserRepository(testDB.GORM)

	name := "nobody"
	missing := uuid.NewString()
	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.UpdateTxVersioned(ctx, tx, missing, repository.UserUpdate{DisplayName: &name}, 0)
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

	before, err := repo.FindByID(ctx, id)
	if err != nil {
		t.Fatalf("FindByID (before): %v", err)
	}
	if before.Version != 0 {
		t.Fatalf("initial Version = %d, want 0", before.Version)
	}

	first := "first"
	got, err := repo.Update(ctx, id, repository.UserUpdate{DisplayName: &first})
	if err != nil {
		t.Fatalf("Update (first): %v", err)
	}
	if got.Version != 1 {
		t.Fatalf("Version after first Update = %d, want 1", got.Version)
	}

	second := "second"
	got, err = repo.Update(ctx, id, repository.UserUpdate{DisplayName: &second})
	if err != nil {
		t.Fatalf("Update (second): %v", err)
	}
	if got.Version != 2 {
		t.Fatalf("Version after second Update = %d, want 2", got.Version)
	}

	reread, err := repo.FindByID(ctx, id)
	if err != nil {
		t.Fatalf("FindByID (after): %v", err)
	}
	if reread.Version != 2 {
		t.Fatalf("re-read Version = %d, want 2", reread.Version)
	}
}

func TestUserRepository_Update_EmptyPatch_KeepsVersion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	id := insertAuthUser(t, ctx)
	repo := repository.NewUserRepository(testDB.GORM)

	got, err := repo.Update(ctx, id, repository.UserUpdate{})
	if err != nil {
		t.Fatalf("Update (empty patch): %v", err)
	}
	if got.Version != 0 {
		t.Fatalf("Version after empty patch = %d, want 0", got.Version)
	}
}

// TestUserRepository_SelfUpdateInvalidatesStaleAdminVersion pins that a
// self-service Update between an admin's read and save makes the admin's
// stale expectedVersion fail instead of overwriting the user's change.
func TestUserRepository_SelfUpdateInvalidatesStaleAdminVersion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	id := insertAuthUser(t, ctx)
	repo := repository.NewUserRepository(testDB.GORM)

	before, err := repo.FindByID(ctx, id)
	if err != nil {
		t.Fatalf("FindByID (before): %v", err)
	}
	if before.Version != 0 {
		t.Fatalf("initial Version = %d, want 0", before.Version)
	}

	self := "self"
	if _, err := repo.Update(ctx, id, repository.UserUpdate{DisplayName: &self}); err != nil {
		t.Fatalf("Update (self): %v", err)
	}

	stale := "admin-stale"
	err = testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.UpdateTxVersioned(ctx, tx, id, repository.UserUpdate{DisplayName: &stale}, before.Version)
	})
	if !errors.Is(err, repository.ErrConcurrentUpdate) {
		t.Fatalf("UpdateTxVersioned (stale admin): want ErrConcurrentUpdate, got %v", err)
	}

	got, err := repo.FindByID(ctx, id)
	if err != nil {
		t.Fatalf("FindByID (after): %v", err)
	}
	if got.DisplayName == nil || string(*got.DisplayName) != self {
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
	hasRole, err := userRoleRepo.HasRole(ctx, userID, "admin")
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

	hasRole, err = userRoleRepo.HasRole(ctx, userID, "admin")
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

	// A user with a recorded last sign-in.
	withTS := uuid.NewString()
	ts := time.Date(2026, 6, 15, 10, 30, 0, 0, time.UTC)
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO auth.users (id, email, last_sign_in_at) VALUES ($1, $2, $3)`,
		withTS, fmt.Sprintf("%s@test", withTS), ts); err != nil {
		t.Fatalf("insert withTS: %v", err)
	}

	// A user that has never signed in (last_sign_in_at NULL).
	noTS := insertAuthUser(t, ctx)
	// An id with no auth.users row at all.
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
