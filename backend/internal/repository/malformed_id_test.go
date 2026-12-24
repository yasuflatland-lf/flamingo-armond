package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"backend/internal/domain"
)

const invalidTextRepresentationDriverName = "repository-invalid-text-representation"

var registerInvalidTextRepresentationDriver sync.Once

type invalidTextRepresentationDriver struct{}

func (invalidTextRepresentationDriver) Open(string) (driver.Conn, error) {
	return invalidTextRepresentationConn{}, nil
}

type invalidTextRepresentationConn struct{}

func invalidTextRepresentationError() error {
	return &pgconn.PgError{Code: "22P02"}
}

func (invalidTextRepresentationConn) Prepare(string) (driver.Stmt, error) {
	return invalidTextRepresentationStmt{}, nil
}

func (invalidTextRepresentationConn) Close() error { return nil }

func (invalidTextRepresentationConn) Begin() (driver.Tx, error) {
	return invalidTextRepresentationTx{}, nil
}

func (invalidTextRepresentationConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return nil, invalidTextRepresentationError()
}

func (invalidTextRepresentationConn) ExecContext(context.Context, string, []driver.NamedValue) (driver.Result, error) {
	return nil, invalidTextRepresentationError()
}

type invalidTextRepresentationStmt struct{}

func (invalidTextRepresentationStmt) Close() error  { return nil }
func (invalidTextRepresentationStmt) NumInput() int { return -1 }

func (invalidTextRepresentationStmt) Exec([]driver.Value) (driver.Result, error) {
	return nil, invalidTextRepresentationError()
}

func (invalidTextRepresentationStmt) Query([]driver.Value) (driver.Rows, error) {
	return nil, invalidTextRepresentationError()
}

type invalidTextRepresentationTx struct{}

func (invalidTextRepresentationTx) Commit() error   { return nil }
func (invalidTextRepresentationTx) Rollback() error { return nil }

func newInvalidTextRepresentationDB(t *testing.T) *gorm.DB {
	t.Helper()
	registerInvalidTextRepresentationDriver.Do(func() {
		sql.Register(invalidTextRepresentationDriverName, invalidTextRepresentationDriver{})
	})
	sqlDB, err := sql.Open(invalidTextRepresentationDriverName, "")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{
		DisableAutomaticPing: true,
		Logger:               logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("gorm.Open: %v", err)
	}
	return db
}

func TestClassifyMalformedClientIDAtRepositoryLookups(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		run  func(context.Context, *gorm.DB) error
		want error
	}{
		{
			name: "cardgroup FindByID",
			run: func(ctx context.Context, db *gorm.DB) error {
				_, err := NewCardgroupRepository(db).FindByID(ctx, "malformed")
				return err
			},
			want: ErrNotFound,
		},
		{
			name: "card FindByID",
			run: func(ctx context.Context, db *gorm.DB) error {
				_, err := NewCardRepository(db).FindByID(ctx, "malformed")
				return err
			},
			want: ErrNotFound,
		},
		{
			name: "master cardgroup FindByID",
			run: func(ctx context.Context, db *gorm.DB) error {
				_, err := NewMasterCardgroupRepository(db).FindByID(ctx, "malformed")
				return err
			},
			want: ErrNotFound,
		},
		{
			name: "master cardgroup FindPublishedByID",
			run: func(ctx context.Context, db *gorm.DB) error {
				_, err := NewMasterCardgroupRepository(db).FindPublishedByID(ctx, "malformed")
				return err
			},
			want: ErrNotFound,
		},
		{
			name: "master cardgroup FindPublishedByIDTx",
			run: func(ctx context.Context, db *gorm.DB) error {
				_, err := NewMasterCardgroupRepository(db).FindPublishedByIDTx(ctx, gormTx{db: db}, "malformed")
				return err
			},
			want: ErrNotFound,
		},
		{
			name: "master card FindByID",
			run: func(ctx context.Context, db *gorm.DB) error {
				_, err := NewMasterCardRepository(db).FindByID(ctx, "malformed")
				return err
			},
			want: ErrNotFound,
		},
		{
			name: "user preference UpsertLastViewedCardgroup",
			run: func(ctx context.Context, db *gorm.DB) error {
				return NewUserPreferenceRepository(db, nil).UpsertLastViewedCardgroup(ctx, domain.UserID("user-id"), domain.CardgroupID("malformed"))
			},
			want: ErrCardgroupNotFound,
		},
		{
			name: "user FindByID",
			run: func(ctx context.Context, db *gorm.DB) error {
				_, err := NewUserRepository(db).FindByID(ctx, "malformed")
				return err
			},
			want: ErrNotFound,
		},
		{
			name: "user UpdateTxVersioned",
			run: func(ctx context.Context, db *gorm.DB) error {
				return NewUserRepository(db).UpdateTxVersioned(ctx, gormTx{db: db}, "malformed", UserUpdate{}, 1)
			},
			want: ErrNotFound,
		},
		{
			name: "user DeleteAuthUserTx",
			run: func(ctx context.Context, db *gorm.DB) error {
				return NewUserRepository(db).DeleteAuthUserTx(ctx, gormTx{db: db}, "malformed")
			},
			want: ErrNotFound,
		},
		{
			name: "role FindByID",
			run: func(ctx context.Context, db *gorm.DB) error {
				_, err := NewRoleRepository(db).FindByID(ctx, "malformed")
				return err
			},
			want: ErrRoleNotFound,
		},
		{
			name: "role UpdateTx",
			run: func(ctx context.Context, db *gorm.DB) error {
				return NewTxRunner(db)(ctx, func(tx Tx) error {
					_, err := NewRoleRepository(db).UpdateTx(ctx, tx, "malformed", domain.RoleName("x"))
					return err
				})
			},
			want: ErrRoleNotFound,
		},
		{
			name: "role DeleteTx",
			run: func(ctx context.Context, db *gorm.DB) error {
				return NewTxRunner(db)(ctx, func(tx Tx) error { return NewRoleRepository(db).DeleteTx(ctx, tx, "malformed") })
			},
			want: ErrRoleNotFound,
		},
		{
			name: "user role HasRoleTx",
			run: func(ctx context.Context, db *gorm.DB) error {
				_, err := NewUserRoleRepository(db).HasRoleTx(ctx, gormTx{db: db}, "malformed", domain.AdminRoleName)
				return err
			},
			want: ErrUserNotFound,
		},
		{
			name: "user role SetUserRolesTx user",
			run: func(ctx context.Context, db *gorm.DB) error {
				return NewUserRoleRepository(db).SetUserRolesTx(ctx, gormTx{db: db}, "malformed", nil)
			},
			want: ErrUserNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := tt.run(context.Background(), newInvalidTextRepresentationDB(t))
			if !errors.Is(err, tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, err)
			}
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) {
				t.Fatalf("classified error must not retain an internal PostgreSQL error: %v", err)
			}
		})
	}
}

func TestFindRolesByIDs_DropsMalformedIDsWithoutQuerying(t *testing.T) {
	t.Parallel()

	db := newInvalidTextRepresentationDB(t)
	got, err := NewRoleRepository(db).FindByIDsTx(context.Background(), gormTx{db: db}, []string{
		"malformed", "urn:uuid:0190a3c4-7d2e-7b1a-9c3f-4e5d6a7b8c9d",
	})
	if err != nil {
		t.Fatalf("expected no query and no error, got %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected an empty map, got %v", got)
	}
}

func TestEmptyIDs_IssueNoQuery(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		run  func(*testing.T, context.Context, *gorm.DB, []string)
	}{
		{
			name: "card FindByIDs",
			run: func(t *testing.T, ctx context.Context, db *gorm.DB, ids []string) {
				got, err := NewCardRepository(db).FindByIDs(ctx, ids)
				require.NoError(t, err)
				require.Empty(t, got)
			},
		},
		{
			name: "card DeleteByIDs",
			run: func(t *testing.T, ctx context.Context, db *gorm.DB, ids []string) {
				got, err := NewCardRepository(db).DeleteByIDs(ctx, "owner-id", ids)
				require.NoError(t, err)
				require.Zero(t, got)
			},
		},
		{
			name: "cardgroup FindByIDs",
			run: func(t *testing.T, ctx context.Context, db *gorm.DB, ids []string) {
				got, err := NewCardgroupRepository(db).FindByIDs(ctx, ids)
				require.NoError(t, err)
				require.Empty(t, got)
			},
		},
		{
			name: "master card DeleteManyTx",
			run: func(t *testing.T, ctx context.Context, db *gorm.DB, ids []string) {
				got, err := NewMasterCardRepository(db).DeleteManyTx(ctx, NewTxForTest(db), ids)
				require.NoError(t, err)
				require.Zero(t, got)
			},
		},
		{
			name: "user card FSRS FindByUserAndCardIDs",
			run: func(t *testing.T, ctx context.Context, db *gorm.DB, ids []string) {
				got, err := NewUserCardFSRSRepository(db).FindByUserAndCardIDs(ctx, "user-id", ids)
				require.NoError(t, err)
				require.NotNil(t, got)
				require.Empty(t, got)
			},
		},
		{
			name: "user card FSRS FindByUserAndCardIDsTx",
			run: func(t *testing.T, ctx context.Context, db *gorm.DB, ids []string) {
				got, err := NewUserCardFSRSRepository(db).FindByUserAndCardIDsTx(ctx, gormTx{db: db}, "user-id", ids)
				require.NoError(t, err)
				require.NotNil(t, got)
				require.Empty(t, got)
			},
		},
		{
			name: "user preference FindByUserIDs",
			run: func(t *testing.T, ctx context.Context, db *gorm.DB, ids []string) {
				got, err := NewUserPreferenceRepository(db, nil).FindByUserIDs(ctx, ids)
				require.NoError(t, err)
				require.Empty(t, got)
			},
		},
		{
			name: "user role ListByUserIDs",
			run: func(t *testing.T, ctx context.Context, db *gorm.DB, ids []string) {
				got, err := NewUserRoleRepository(db).ListByUserIDs(ctx, ids)
				require.NoError(t, err)
				require.NotNil(t, got)
				require.Empty(t, got)
			},
		},
		{
			name: "user LastSignInByUserIDs",
			run: func(t *testing.T, ctx context.Context, db *gorm.DB, ids []string) {
				got, err := NewUserRepository(db).LastSignInByUserIDs(ctx, ids)
				require.NoError(t, err)
				require.Empty(t, got)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := newInvalidTextRepresentationDB(t)
			tt.run(t, t.Context(), db, nil)
			tt.run(t, t.Context(), db, []string{})
		})
	}
}
