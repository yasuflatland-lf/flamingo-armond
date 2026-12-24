package database_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/google/uuid"
)

type masterRLSFixture struct {
	nonAdminUser string
	adminUser    string
	groupID      string
	cardID       string
}

// Policy probes re-grant writes within rolled-back transactions because API roles lack write grants.
func TestMasterTablesRLS_AdminOnly(t *testing.T) {
	ctx := context.Background()
	db := openMigratedDB(t)
	defer db.Close()

	fx := createMasterRLSFixture(t, ctx, sqlDBForTest(t, db))

	authPool := openAuthenticatedPool(t, ctx)
	defer authPool.Close()

	probePool := openPolicyProbePool(t, ctx)
	defer probePool.Close()

	t.Run("master_cardgroups", func(t *testing.T) {
		assertCount(t, queryCountAs(t, ctx, authPool, fx.nonAdminUser,
			`SELECT count(*) FROM public.master_cardgroups WHERE id = $1`, fx.groupID), 0)
		assertCount(t, queryCountAs(t, ctx, authPool, fx.adminUser,
			`SELECT count(*) FROM public.master_cardgroups WHERE id = $1`, fx.groupID), 1)

		execDeniedAs(t, ctx, probePool, fx.nonAdminUser,
			`INSERT INTO public.master_cardgroups (name) VALUES ($1)`, "non-admin blocked group "+uuid.NewString())
		assertRows(t, execOKAs(t, ctx, probePool, fx.adminUser,
			`INSERT INTO public.master_cardgroups (name) VALUES ($1)`, "admin created group "+uuid.NewString()), 1)
	})

	t.Run("master_cards", func(t *testing.T) {
		assertCount(t, queryCountAs(t, ctx, authPool, fx.nonAdminUser,
			`SELECT count(*) FROM public.master_cards WHERE id = $1`, fx.cardID), 0)
		assertCount(t, queryCountAs(t, ctx, authPool, fx.adminUser,
			`SELECT count(*) FROM public.master_cards WHERE id = $1`, fx.cardID), 1)

		execDeniedAs(t, ctx, probePool, fx.nonAdminUser, insertMasterCardSQL(),
			uuid.NewString(), fx.groupID, "non-admin blocked card front", "Back")
		assertRows(t, execOKAs(t, ctx, probePool, fx.adminUser, insertMasterCardSQL(),
			uuid.NewString(), fx.groupID, "admin created card front", "Back"), 1)
	})
}

func createMasterRLSFixture(t *testing.T, ctx context.Context, sqlDB *sql.DB) masterRLSFixture {
	t.Helper()

	nonAdminUser := insertRLSAuthUser(t, ctx, sqlDB)
	adminUser := insertRLSAuthUser(t, ctx, sqlDB)

	var adminRoleID string
	if err := sqlDB.QueryRowContext(ctx,
		`SELECT id FROM public.roles WHERE name = 'admin'`).Scan(&adminRoleID); err != nil {
		t.Fatalf("query admin role: %v", err)
	}
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO public.user_roles (user_id, role_id) VALUES ($1, $2)`,
		adminUser, adminRoleID); err != nil {
		t.Fatalf("grant admin role: %v", err)
	}

	// Seed rows through the privileged connection to ensure SELECT-denial assertions cannot pass on empty tables.
	groupID := uuid.NewString()
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO public.master_cardgroups (id, name) VALUES ($1, $2)`,
		groupID, "seeded master group "+uuid.NewString()); err != nil {
		t.Fatalf("seed master_cardgroups: %v", err)
	}

	cardID := uuid.NewString()
	if _, err := sqlDB.ExecContext(ctx, insertMasterCardSQL(),
		cardID, groupID, "seeded master card front", "Back"); err != nil {
		t.Fatalf("seed master_cards: %v", err)
	}

	return masterRLSFixture{
		nonAdminUser: nonAdminUser,
		adminUser:    adminUser,
		groupID:      groupID,
		cardID:       cardID,
	}
}

func insertMasterCardSQL() string {
	return `
        INSERT INTO public.master_cards (id, master_cardgroup_id, front, back)
        VALUES ($1, $2, $3, $4)
    `
}
