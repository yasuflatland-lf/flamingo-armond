package database_test

import (
	"context"
	"testing"
	"time"

	"backend/internal/database"
)

// Parallel execution would race other tests because migrations change global suite state.
func TestCapUserCardFSRSDueAt180Days_DownUpRoundtrip(t *testing.T) {
	const (
		beforeCap uint = 20261225000001
		afterCap  uint = 20261226000001
		day            = 24 * time.Hour
		limit          = 4320 * time.Hour
	)

	ctx := context.Background()
	db := openMigratedDB(t)
	defer db.Close()
	t.Cleanup(func() {
		if err := database.Migrate(testDSN); err != nil {
			t.Errorf("restore latest migration: %v", err)
		}
	})

	sqlDB := sqlDBForTest(t, db)
	userID := insertRLSAuthUser(t, ctx, sqlDB)
	groupID := insertRLSCardgroup(t, ctx, sqlDB, userID, "FSRS due cap")
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	type metrics struct {
		stability, difficulty float64
		reps, lapses, state   int
	}
	rows := []struct {
		name, cardID    string
		lastReview, due time.Time
		days            int
		capDue          bool
		saved           metrics
	}{
		{name: "A", lastReview: base, due: base.Add(397 * day), days: 397, capDue: true},
		{name: "B", lastReview: base, due: base.Add(limit + time.Microsecond), days: 181, capDue: true},
		{name: "C", lastReview: base, due: base.Add(limit), days: 180},
		{name: "D", lastReview: base, due: base.Add(57 * day), days: 57},
		{name: "E", lastReview: base.Add(-400 * day), due: base.Add(1475 * day), days: 1875, capDue: true},
	}
	for i := range rows {
		r := &rows[i]
		r.cardID = insertRLSCard(t, ctx, sqlDB, groupID, r.name)
		s := &r.saved
		err := sqlDB.QueryRowContext(ctx, `
			INSERT INTO public.user_card_fsrs (
				user_id, card_id, state, due, stability, difficulty,
				reps, lapses, last_review, scheduled_days
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			RETURNING stability, difficulty, reps, lapses, state, last_review
		`, userID, r.cardID, i%4, r.due, 10.5+float64(i), 2.5+float64(i), 20+i, 5+i, r.lastReview, r.days).
			Scan(&s.stability, &s.difficulty, &s.reps, &s.lapses, &s.state, &r.lastReview)
		if err != nil {
			t.Fatalf("seed row %s: %v", r.name, err)
		}
	}

	m, err := database.NewMigrateInstanceForTest(testDSN)
	if err != nil {
		t.Fatalf("NewMigrateInstanceForTest: %v", err)
	}
	defer func() {
		if srcErr, dbErr := m.Close(); srcErr != nil || dbErr != nil {
			t.Logf("migrate close: src_err=%v db_err=%v", srcErr, dbErr)
		}
	}()

	for step, version := range []uint{beforeCap, afterCap, beforeCap, afterCap} {
		if err := m.Migrate(version); err != nil {
			t.Fatalf("migrate to version %d: %v", version, err)
		}
		for _, r := range rows {
			var got metrics
			var due, lastReview time.Time
			var days int
			err := sqlDB.QueryRowContext(ctx, `
				SELECT due, scheduled_days, stability, difficulty, reps, lapses, state, last_review
				FROM public.user_card_fsrs WHERE user_id = $1 AND card_id = $2
			`, userID, r.cardID).Scan(&due, &days, &got.stability, &got.difficulty,
				&got.reps, &got.lapses, &got.state, &lastReview)
			if err != nil {
				t.Fatalf("read row %s: %v", r.name, err)
			}
			if got != r.saved || !lastReview.Equal(r.lastReview) {
				t.Fatalf("step %d row %s: got %+v last_review=%s, want %+v last_review=%s",
					step, r.name, got, lastReview, r.saved, r.lastReview)
			}
			wantDue, wantDays := r.due, r.days
			if step > 0 && r.capDue {
				wantDue, wantDays = r.lastReview.Add(limit), 180
			}
			if !due.Equal(wantDue) || days != wantDays {
				t.Fatalf("step %d row %s: got due=%s scheduled_days=%d, want %s and %d",
					step, r.name, due, days, wantDue, wantDays)
			}
		}
		if version == afterCap {
			var count int
			if err := sqlDB.QueryRowContext(ctx, `
				SELECT count(*) FROM public.user_card_fsrs
				WHERE user_id = $1 AND due > last_review + interval '4320 hours'
			`, userID).Scan(&count); err != nil {
				t.Fatalf("count rows beyond cap: %v", err)
			}
			if count != 0 {
				t.Fatalf("step %d: %d rows beyond cap, want 0", step, count)
			}
		}
	}

	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		t.Fatalf("acquire connection: %v", err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "SET TIME ZONE 'America/New_York'"); err != nil {
		t.Fatalf("set time zone: %v", err)
	}
	defer func() {
		if _, err := conn.ExecContext(ctx, "RESET TIME ZONE"); err != nil {
			t.Errorf("reset time zone: %v", err)
		}
	}()
	var zone string
	var due time.Time
	var atLimit bool
	if err := conn.QueryRowContext(ctx, `
		SELECT current_setting('TimeZone'), due, due = last_review + interval '4320 hours'
		FROM public.user_card_fsrs WHERE user_id = $1 AND card_id = $2
	`, userID, rows[0].cardID).Scan(&zone, &due, &atLimit); err != nil {
		t.Fatalf("read row A in New York: %v", err)
	}
	if zone != "America/New_York" || !atLimit || !due.Equal(base.Add(limit)) {
		t.Fatalf("row A: zone=%s due=%s atLimit=%t, want America/New_York, %s and true",
			zone, due, atLimit, base.Add(limit))
	}
}
