package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"backend/internal/database"
	"backend/internal/database/testsupport"
	_ "github.com/jackc/pgx/v5/stdlib"
)

var testDBURL string

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	ctx := context.Background()
	container, err := tcpostgres.Run(ctx,
		"postgres:17-alpine",
		tcpostgres.WithDatabase("flamingo_test"),
		tcpostgres.WithUsername("test"),
		tcpostgres.WithPassword("test"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "tcpostgres run: %v\n", err)
		return 1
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
		fmt.Fprintf(os.Stderr, "bootstrap: %v\n", err)
		return 1
	}
	if err := database.Migrate(dsn); err != nil {
		fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		return 1
	}
	testDBURL = dsn
	return m.Run()
}

func openPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(testDBURL)
	require.NoError(t, err)
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	return pool
}

func insertAuthUser(t *testing.T, pool *pgxpool.Pool, id, email string) {
	t.Helper()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO auth.users(id, email) VALUES ($1, $2)`,
		id, email)
	require.NoError(t, err)
}

func cleanTables(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	_, err := pool.Exec(context.Background(),
		`TRUNCATE public.user_card_fsrs, public.cards, public.cardgroups, auth.users CASCADE`)
	require.NoError(t, err)
}

func countRows(t *testing.T, pool *pgxpool.Pool, table string) int {
	t.Helper()
	var n int
	err := pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM `+table).Scan(&n)
	require.NoError(t, err)
	return n
}

func TestDump_WritesValidJSON(t *testing.T) {
	pool := openPool(t)
	cleanTables(t, pool)

	ctx := context.Background()
	userID := uuid.New().String()
	email := "dump@example.com"
	insertAuthUser(t, pool, userID, email)

	cgID := uuid.New().String()
	_, err := pool.Exec(ctx,
		`INSERT INTO public.cardgroups (id, owner_id, name, created_at, updated_at)
		 VALUES ($1, $2, $3, now(), now())`,
		cgID, userID, "Test Group")
	require.NoError(t, err)

	cardID := uuid.New().String()
	_, err = pool.Exec(ctx,
		`INSERT INTO public.cards (id, cardgroup_id, front, back, position, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, 4, now(), now())`,
		cardID, cgID, "Front text", "Back text")
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
			INSERT INTO public.user_card_fsrs
			(user_id, card_id, state, due, stability, difficulty, reps, lapses, last_review, scheduled_days)
			VALUES ($1, $2, 0, now(), 1.0, 5.0, 0, 0, now(), 0)`,
		userID, cardID)
	require.NoError(t, err)

	tmpFile := t.TempDir() + "/dump.json"
	err = runDump(testDBURL, tmpFile)
	require.NoError(t, err)

	data, err := os.ReadFile(tmpFile)
	require.NoError(t, err)

	var df DumpFile
	err = json.Unmarshal(data, &df)
	require.NoError(t, err)

	assert.Equal(t, 1, df.Version)
	assert.Len(t, df.Cardgroups, 1)
	require.Len(t, df.Cards, 1)
	assert.Equal(t, 4, df.Cards[0].Position)
	assert.Len(t, df.UserCardFSRS, 1)
	require.Len(t, df.UserMap, 1)
	assert.Equal(t, email, df.UserMap[0].Email)
}

func TestDumpImport_RoundTripPreservesPosition(t *testing.T) {
	pool := openPool(t)
	cleanTables(t, pool)

	ctx := context.Background()
	userID := uuid.New().String()
	insertAuthUser(t, pool, userID, "position-roundtrip@example.com")

	cgID := uuid.New().String()
	_, err := pool.Exec(ctx,
		`INSERT INTO public.cardgroups (id, owner_id, name, created_at, updated_at)
		 VALUES ($1, $2, $3, now(), now())`,
		cgID, userID, "Position Group")
	require.NoError(t, err)

	firstCardID := uuid.New().String()
	secondCardID := uuid.New().String()
	_, err = pool.Exec(ctx,
		`INSERT INTO public.cards (id, cardgroup_id, front, back, position, created_at, updated_at)
		 VALUES ($1, $3, 'First front', 'First back', 7, now(), now()),
		        ($2, $3, 'Second front', 'Second back', 3, now(), now())`,
		firstCardID, secondCardID, cgID)
	require.NoError(t, err)

	tmpFile := t.TempDir() + "/dump.json"
	err = runDump(testDBURL, tmpFile)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `DELETE FROM public.cards`)
	require.NoError(t, err)

	err = runImport(testDBURL, tmpFile)
	require.NoError(t, err)

	assert.Equal(t, 2, countRows(t, pool, "public.cards"))
	var position int
	err = pool.QueryRow(ctx,
		`SELECT position FROM public.cards WHERE id = $1`, firstCardID).Scan(&position)
	require.NoError(t, err)
	assert.Equal(t, 7, position)

	err = pool.QueryRow(ctx,
		`SELECT position FROM public.cards WHERE id = $1`, secondCardID).Scan(&position)
	require.NoError(t, err)
	assert.Equal(t, 3, position)
}

func TestImport_UpdatesPositionOnConflict(t *testing.T) {
	pool := openPool(t)
	cleanTables(t, pool)

	ctx := context.Background()
	userID := uuid.New().String()
	email := "position-conflict@example.com"
	insertAuthUser(t, pool, userID, email)

	cgID := uuid.New().String()
	_, err := pool.Exec(ctx,
		`INSERT INTO public.cardgroups (id, owner_id, name, created_at, updated_at)
		 VALUES ($1, $2, $3, now(), now())`,
		cgID, userID, "Position Group")
	require.NoError(t, err)

	cardID := uuid.New().String()
	_, err = pool.Exec(ctx,
		`INSERT INTO public.cards (id, cardgroup_id, front, back, position, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, 0, now(), now())`,
		cardID, cgID, "Front", "Back")
	require.NoError(t, err)

	now := time.Now().UTC()
	df := DumpFile{
		Version:  1,
		DumpedAt: now,
		UserMap:  []UserEntry{{SourceUUID: userID, Email: email}},
		Cardgroups: []CGEntry{{
			ID: cgID, OwnerID: userID, Name: "Position Group",
			CreatedAt: now, UpdatedAt: now,
		}},
		Cards: []CardEntry{{
			ID: cardID, CardgroupID: cgID, Front: "Front", Back: "Back",
			Position: 5, CreatedAt: now, UpdatedAt: now,
		}},
	}

	data, err := json.MarshalIndent(df, "", "  ")
	require.NoError(t, err)
	tmpFile := t.TempDir() + "/dump.json"
	err = os.WriteFile(tmpFile, data, 0o600)
	require.NoError(t, err)

	err = runImport(testDBURL, tmpFile)
	require.NoError(t, err)

	var position int
	err = pool.QueryRow(ctx,
		`SELECT position FROM public.cards WHERE id = $1`, cardID).Scan(&position)
	require.NoError(t, err)
	assert.Equal(t, 5, position)
}

func TestImport_DumpWithoutPositionImportsAsZero(t *testing.T) {
	pool := openPool(t)
	cleanTables(t, pool)

	ctx := context.Background()
	userID := uuid.New().String()
	email := "legacy-position@example.com"
	insertAuthUser(t, pool, userID, email)

	cgID := uuid.New().String()
	cardID := uuid.New().String()
	now := time.Now().UTC()
	df := map[string]any{
		"version":   1,
		"dumped_at": now,
		"user_map":  []UserEntry{{SourceUUID: userID, Email: email}},
		"cardgroups": []CGEntry{{
			ID: cgID, OwnerID: userID, Name: "Legacy Group",
			CreatedAt: now, UpdatedAt: now,
		}},
		"cards": []map[string]any{{
			"id":           cardID,
			"cardgroup_id": cgID,
			"front":        "Front",
			"back":         "Back",
			"created_at":   now,
			"updated_at":   now,
		}},
		"user_card_fsrs": []FSRSEntry{},
	}

	data, err := json.MarshalIndent(df, "", "  ")
	require.NoError(t, err)
	tmpFile := t.TempDir() + "/dump.json"
	err = os.WriteFile(tmpFile, data, 0o600)
	require.NoError(t, err)

	err = runImport(testDBURL, tmpFile)
	require.NoError(t, err)

	var position int
	err = pool.QueryRow(ctx,
		`SELECT position FROM public.cards WHERE id = $1`, cardID).Scan(&position)
	require.NoError(t, err)
	assert.Equal(t, 0, position)
}

func TestImport_Idempotent(t *testing.T) {
	pool := openPool(t)
	cleanTables(t, pool)

	ctx := context.Background()
	userID := uuid.New().String()
	insertAuthUser(t, pool, userID, "idempotent@example.com")

	cgID := uuid.New().String()
	_, err := pool.Exec(ctx,
		`INSERT INTO public.cardgroups (id, owner_id, name, created_at, updated_at)
		 VALUES ($1, $2, $3, now(), now())`,
		cgID, userID, "Idempotent Group")
	require.NoError(t, err)

	cardID := uuid.New().String()
	_, err = pool.Exec(ctx,
		`INSERT INTO public.cards (id, cardgroup_id, front, back, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, now(), now())`,
		cardID, cgID, "Front", "Back")
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
			INSERT INTO public.user_card_fsrs
			(user_id, card_id, state, due, stability, difficulty, reps, lapses, last_review, scheduled_days)
			VALUES ($1, $2, 0, now(), 1.0, 5.0, 0, 0, now(), 0)`,
		userID, cardID)
	require.NoError(t, err)

	tmpFile := t.TempDir() + "/dump.json"
	err = runDump(testDBURL, tmpFile)
	require.NoError(t, err)

	err = runImport(testDBURL, tmpFile)
	require.NoError(t, err)

	cgCount := countRows(t, pool, "public.cardgroups")
	cardCount := countRows(t, pool, "public.cards")
	fsrsCount := countRows(t, pool, "public.user_card_fsrs")

	assert.Equal(t, 1, cgCount)
	assert.Equal(t, 1, cardCount)
	assert.Equal(t, 1, fsrsCount)

	err = runImport(testDBURL, tmpFile)
	require.NoError(t, err)

	assert.Equal(t, cgCount, countRows(t, pool, "public.cardgroups"))
	assert.Equal(t, cardCount, countRows(t, pool, "public.cards"))
	assert.Equal(t, fsrsCount, countRows(t, pool, "public.user_card_fsrs"))
}

func TestImport_SkipsUnknownEmail(t *testing.T) {
	pool := openPool(t)
	cleanTables(t, pool)

	unknownUserID := uuid.New().String()
	cgID := uuid.New().String()
	now := time.Now().UTC()

	df := DumpFile{
		Version:  1,
		DumpedAt: now,
		UserMap: []UserEntry{
			{SourceUUID: unknownUserID, Email: "unknown@example.com"},
		},
		Cardgroups: []CGEntry{
			{
				ID:        cgID,
				OwnerID:   unknownUserID,
				Name:      "Should be skipped",
				CreatedAt: now,
				UpdatedAt: now,
			},
		},
		Cards:        []CardEntry{},
		UserCardFSRS: []FSRSEntry{},
	}

	data, err := json.MarshalIndent(df, "", "  ")
	require.NoError(t, err)

	tmpFile := t.TempDir() + "/dump.json"
	err = os.WriteFile(tmpFile, data, 0o644)
	require.NoError(t, err)

	err = runImport(testDBURL, tmpFile)
	require.NoError(t, err)

	var count int
	err = pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM public.cardgroups`).Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 0, count)
}

func TestImport_RemapsOwnerID(t *testing.T) {
	pool := openPool(t)
	cleanTables(t, pool)

	ctx := context.Background()

	// TRUNCATE public.cardgroups CASCADE would also clear public.users via last_viewed_cardgroup_id.
	sourceID := uuid.New().String()
	cgID := uuid.New().String()
	now := time.Now().UTC()

	df := DumpFile{
		Version:  1,
		DumpedAt: now,
		UserMap: []UserEntry{
			{SourceUUID: sourceID, Email: "remap@example.com"},
		},
		Cardgroups: []CGEntry{
			{
				ID:        cgID,
				OwnerID:   sourceID,
				Name:      "Remap Group",
				CreatedAt: now,
				UpdatedAt: now,
			},
		},
		Cards:        []CardEntry{},
		UserCardFSRS: []FSRSEntry{},
	}

	data, err := json.MarshalIndent(df, "", "  ")
	require.NoError(t, err)

	tmpFile := t.TempDir() + "/dump.json"
	err = os.WriteFile(tmpFile, data, 0o644)
	require.NoError(t, err)

	targetID := uuid.New().String()
	insertAuthUser(t, pool, targetID, "remap@example.com")

	err = runImport(testDBURL, tmpFile)
	require.NoError(t, err)

	var ownerID string
	err = pool.QueryRow(ctx,
		`SELECT owner_id FROM public.cardgroups WHERE id = $1`, cgID).Scan(&ownerID)
	require.NoError(t, err, "cardgroup should have been inserted")

	assert.Equal(t, targetID, ownerID, "owner_id should be remapped to the target UUID")
	assert.NotEqual(t, sourceID, ownerID, "owner_id must not remain as the source UUID")
}

func TestImport_InvalidJSON(t *testing.T) {
	tmpFile := t.TempDir() + "/dump.json"
	err := os.WriteFile(tmpFile, []byte("{not valid json"), 0o644)
	require.NoError(t, err)

	err = runImport(testDBURL, tmpFile)
	require.Error(t, err)
}

func TestImport_VersionMismatch(t *testing.T) {
	for _, version := range []int{0, 2, 99} {
		df := DumpFile{Version: version, DumpedAt: time.Now().UTC()}
		data, err := json.MarshalIndent(df, "", "  ")
		require.NoError(t, err)

		tmpFile := t.TempDir() + "/dump.json"
		err = os.WriteFile(tmpFile, data, 0o644)
		require.NoError(t, err)

		err = runImport(testDBURL, tmpFile)
		require.Error(t, err)
	}
}

func TestImport_RemapsFSRSUserID(t *testing.T) {
	pool := openPool(t)
	cleanTables(t, pool)

	ctx := context.Background()
	sourceID := uuid.New().String()
	targetID := uuid.New().String()
	cgID := uuid.New().String()
	cardID := uuid.New().String()
	now := time.Now().UTC()

	insertAuthUser(t, pool, targetID, "fsrs-remap@example.com")

	df := DumpFile{
		Version:  1,
		DumpedAt: now,
		UserMap:  []UserEntry{{SourceUUID: sourceID, Email: "fsrs-remap@example.com"}},
		Cardgroups: []CGEntry{{
			ID: cgID, OwnerID: sourceID, Name: "FSRS Remap Group",
			CreatedAt: now, UpdatedAt: now,
		}},
		Cards: []CardEntry{{
			ID: cardID, CardgroupID: cgID, Front: "Q", Back: "A",
			CreatedAt: now, UpdatedAt: now,
		}},
		UserCardFSRS: []FSRSEntry{{
			UserID: sourceID, CardID: cardID, State: 0,
			Due: now, Stability: 1.0, Difficulty: 5.0,
			Reps: 0, Lapses: 0, LastReview: now,
			ScheduledDays: 0,
			CreatedAt:     now, UpdatedAt: now,
		}},
	}

	data, err := json.MarshalIndent(df, "", "  ")
	require.NoError(t, err)
	tmpFile := t.TempDir() + "/dump.json"
	err = os.WriteFile(tmpFile, data, 0o644)
	require.NoError(t, err)

	err = runImport(testDBURL, tmpFile)
	require.NoError(t, err)

	var fsrsUserID string
	err = pool.QueryRow(ctx,
		`SELECT user_id FROM public.user_card_fsrs WHERE card_id = $1`, cardID).Scan(&fsrsUserID)
	require.NoError(t, err, "fsrs row should have been inserted")
	assert.Equal(t, targetID, fsrsUserID, "user_id should be remapped to target UUID")
	assert.NotEqual(t, sourceID, fsrsUserID)
}

func TestImport_SkipsCascade(t *testing.T) {
	pool := openPool(t)
	cleanTables(t, pool)

	unknownUserID := uuid.New().String()
	knownUserID := uuid.New().String()
	knownTargetID := uuid.New().String()
	cgID := uuid.New().String()
	cardID := uuid.New().String()
	now := time.Now().UTC()

	insertAuthUser(t, pool, knownTargetID, "known@example.com")

	df := DumpFile{
		Version:  1,
		DumpedAt: now,
		UserMap: []UserEntry{
			{SourceUUID: unknownUserID, Email: "unknown@example.com"},
			{SourceUUID: knownUserID, Email: "known@example.com"},
		},
		Cardgroups: []CGEntry{{
			ID: cgID, OwnerID: unknownUserID, Name: "Skipped Group",
			CreatedAt: now, UpdatedAt: now,
		}},
		Cards: []CardEntry{{
			ID: cardID, CardgroupID: cgID, Front: "Q", Back: "A",
			CreatedAt: now, UpdatedAt: now,
		}},
		UserCardFSRS: []FSRSEntry{
			{
				UserID: unknownUserID, CardID: cardID, State: 0,
				Due: now, Stability: 1.0, Difficulty: 5.0,
				Reps: 0, Lapses: 0, LastReview: now,
				ScheduledDays: 0,
				CreatedAt:     now, UpdatedAt: now,
			},
			{
				UserID: knownUserID, CardID: cardID, State: 0,
				Due: now, Stability: 1.0, Difficulty: 5.0,
				Reps: 0, Lapses: 0, LastReview: now,
				ScheduledDays: 0,
				CreatedAt:     now, UpdatedAt: now,
			},
		},
	}

	data, err := json.MarshalIndent(df, "", "  ")
	require.NoError(t, err)
	tmpFile := t.TempDir() + "/dump.json"
	err = os.WriteFile(tmpFile, data, 0o644)
	require.NoError(t, err)

	err = runImport(testDBURL, tmpFile)
	require.NoError(t, err)

	assert.Equal(t, 0, countRows(t, pool, "public.cardgroups"), "cardgroup owned by unknown user should be skipped")
	assert.Equal(t, 0, countRows(t, pool, "public.cards"), "card in skipped cardgroup should be cascaded-skipped")
	assert.Equal(t, 0, countRows(t, pool, "public.user_card_fsrs"), "fsrs row for unknown user skipped by user guard; fsrs row for known user skipped by skippedCards guard (card never inserted)")
}
