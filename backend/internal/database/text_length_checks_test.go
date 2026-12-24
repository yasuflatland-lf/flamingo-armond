package database_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestTextLengthChecks_UpperBounds(t *testing.T) {
	ctx := context.Background()
	db := openMigratedDB(t)
	defer db.Close()

	sqlDB := sqlDBForTest(t, db)
	ownerID := insertRLSAuthUser(t, ctx, sqlDB)
	groupID := insertRLSCardgroup(t, ctx, sqlDB, ownerID, "Length checks")
	var masterGroupID string
	if err := sqlDB.QueryRowContext(ctx,
		`INSERT INTO public.master_cardgroups (name) VALUES ($1) RETURNING id`, "Length checks "+uuid.NewString()).Scan(&masterGroupID); err != nil {
		t.Fatalf("insert master cardgroup: %v", err)
	}

	cases := []struct {
		constraint string
		limit      int
		insert     string
		args       []any
	}{
		{"cardgroups_name_length", 2000,
			`INSERT INTO public.cardgroups (owner_id, name) VALUES ($1, $2)`, []any{ownerID}},
		{"cards_front_length", 10000,
			`INSERT INTO public.cards (cardgroup_id, front, back) VALUES ($1, $2, 'Back')`, []any{groupID}},
		{"cards_back_length", 10000,
			`INSERT INTO public.cards (cardgroup_id, front, back) VALUES ($1, gen_random_uuid()::text, $2)`, []any{groupID}},
		{"master_cardgroups_name_length", 2000,
			`INSERT INTO public.master_cardgroups (name) VALUES ($1)`, nil},
		{"master_cards_front_length", 10000,
			`INSERT INTO public.master_cards (master_cardgroup_id, front, back) VALUES ($1, $2, 'Back')`, []any{masterGroupID}},
		{"master_cards_back_length", 10000,
			`INSERT INTO public.master_cards (master_cardgroup_id, front, back) VALUES ($1, gen_random_uuid()::text, $2)`, []any{masterGroupID}},
	}
	for _, tc := range cases {
		t.Run(tc.constraint, func(t *testing.T) {
			tx, err := db.Pool.Begin(ctx)
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			defer tx.Rollback(ctx)

			value := strings.Repeat("x", tc.limit)
			if tc.constraint == "master_cardgroups_name_length" {
				suffix := uuid.NewString()
				value = value[:tc.limit-len(suffix)] + suffix
			}
			if _, err := tx.Exec(ctx, tc.insert, append(tc.args, value)...); err != nil {
				t.Fatalf("insert at length %d: %v", tc.limit, err)
			}
			_, err = tx.Exec(ctx, tc.insert, append(tc.args, value+"x")...)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != "23514" || pgErr.ConstraintName != tc.constraint {
				t.Fatalf("insert at length %d: got %v, want 23514 on %s", tc.limit+1, err, tc.constraint)
			}
		})
	}
}
