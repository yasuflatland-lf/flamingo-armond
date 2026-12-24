package repository_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	"backend/internal/domain"
	"backend/internal/repository"
)

func insertCardgroupForUser(t *testing.T, ctx context.Context, ownerID, name string) string {
	t.Helper()
	sqlDB := sqlDBHandle(t)
	id := uuid.NewString()
	now := time.Now().UTC()
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO public.cardgroups (id, owner_id, name, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $4)`,
		id, ownerID, name, now); err != nil {
		t.Fatalf("insertCardgroupForUser %q: %v", name, err)
	}
	return id
}

func prefUpdatedAt(t *testing.T, ctx context.Context, userID string) time.Time {
	t.Helper()
	sqlDB := sqlDBHandle(t)
	var ts time.Time
	if err := sqlDB.QueryRowContext(ctx,
		`SELECT updated_at FROM public.user_preferences WHERE user_id = $1`, userID).
		Scan(&ts); err != nil {
		t.Fatalf("read user_preferences.updated_at for user %q: %v", userID, err)
	}
	return ts
}

func prefRowExists(t *testing.T, ctx context.Context, userID string) bool {
	t.Helper()
	sqlDB := sqlDBHandle(t)
	var count int
	if err := sqlDB.QueryRowContext(ctx,
		`SELECT count(*) FROM public.user_preferences WHERE user_id = $1`, userID).
		Scan(&count); err != nil {
		t.Fatalf("count user_preferences for user %q: %v", userID, err)
	}
	return count > 0
}

func TestUserPreferenceRepository_Upsert_UpdateRow(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	userID := insertAuthUser(t, ctx)
	cg1 := insertCardgroupForUser(t, ctx, userID, "first-cg")
	cg2 := insertCardgroupForUser(t, ctx, userID, "second-cg")

	repo := repository.NewUserPreferenceRepository(testDB.GORM, slog.New(slog.DiscardHandler))
	if err := repo.UpsertLastViewedCardgroup(ctx, domain.UserID(userID), domain.CardgroupID(cg1)); err != nil {
		t.Fatalf("UpsertLastViewedCardgroup (first): %v", err)
	}
	ts1 := prefUpdatedAt(t, ctx, userID)

	// Give Postgres now() time to advance.
	time.Sleep(5 * time.Millisecond)

	if err := repo.UpsertLastViewedCardgroup(ctx, domain.UserID(userID), domain.CardgroupID(cg2)); err != nil {
		t.Fatalf("UpsertLastViewedCardgroup (second): %v", err)
	}
	ts2 := prefUpdatedAt(t, ctx, userID)

	if !ts2.After(ts1) {
		t.Fatalf("updated_at should advance on second UPSERT: first=%v second=%v", ts1, ts2)
	}

	sqlDB := sqlDBHandle(t)
	var lastViewedID string
	if err := sqlDB.QueryRowContext(ctx,
		`SELECT last_viewed_cardgroup_id FROM public.user_preferences WHERE user_id = $1`, userID).
		Scan(&lastViewedID); err != nil {
		t.Fatalf("read last_viewed_cardgroup_id: %v", err)
	}
	if lastViewedID != cg2 {
		t.Fatalf("last_viewed_cardgroup_id = %q, want %q", lastViewedID, cg2)
	}
}

// Distinct errors would let callers probe for other users' cardgroups.
func TestUserPreferenceRepository_Upsert_NonExistentCardgroup(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	userID := insertAuthUser(t, ctx)

	repo := repository.NewUserPreferenceRepository(testDB.GORM, slog.New(slog.DiscardHandler))
	err := repo.UpsertLastViewedCardgroup(ctx, domain.UserID(userID), domain.CardgroupID(uuid.NewString()))
	if !errors.Is(err, repository.ErrCardgroupNotFound) {
		t.Fatalf("want ErrCardgroupNotFound for non-existent cardgroup, got %v", err)
	}
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("want errors.Is(_, ErrNotFound) true, got %v", err)
	}
	if prefRowExists(t, ctx, userID) {
		t.Fatal("missing cardgroup UPSERT must not write a user_preferences row")
	}
}

func TestUserPreferenceRepository_FindByUserIDs_Found(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	userA := insertAuthUser(t, ctx)
	userB := insertAuthUser(t, ctx)
	cgA := insertCardgroupForUser(t, ctx, userA, "ids-cg-a")
	cgB := insertCardgroupForUser(t, ctx, userB, "ids-cg-b")

	repo := repository.NewUserPreferenceRepository(testDB.GORM, slog.New(slog.DiscardHandler))
	if err := repo.UpsertLastViewedCardgroup(ctx, domain.UserID(userA), domain.CardgroupID(cgA)); err != nil {
		t.Fatalf("upsert A: %v", err)
	}
	if err := repo.UpsertLastViewedCardgroup(ctx, domain.UserID(userB), domain.CardgroupID(cgB)); err != nil {
		t.Fatalf("upsert B: %v", err)
	}

	prefs, err := repo.FindByUserIDs(ctx, []string{userA, userB})
	if err != nil {
		t.Fatalf("FindByUserIDs: %v", err)
	}
	if len(prefs) != 2 {
		t.Fatalf("expected 2 results, got %d", len(prefs))
	}
	want := map[string]domain.CardgroupID{userA: domain.CardgroupID(cgA), userB: domain.CardgroupID(cgB)}
	for _, pref := range prefs {
		uid := string(pref.UserID)
		id, ok := want[uid]
		if !ok || pref.LastViewedCardgroupID == nil || *pref.LastViewedCardgroupID != id {
			t.Fatalf("unexpected preference for %q: LastViewedCardgroupID = %v, want %q", uid, pref.LastViewedCardgroupID, id)
		}
		delete(want, uid)
	}
}

func TestUserPreferenceRepository_FindByUserIDs_MissingUser(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	userID := insertAuthUser(t, ctx)
	cgID := insertCardgroupForUser(t, ctx, userID, "partial-cg")

	repo := repository.NewUserPreferenceRepository(testDB.GORM, slog.New(slog.DiscardHandler))
	if err := repo.UpsertLastViewedCardgroup(ctx, domain.UserID(userID), domain.CardgroupID(cgID)); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	missing := uuid.NewString()
	prefs, err := repo.FindByUserIDs(ctx, []string{userID, missing})
	if err != nil {
		t.Fatalf("FindByUserIDs: %v", err)
	}
	if len(prefs) != 1 {
		t.Fatalf("expected 1 result, got %d", len(prefs))
	}
	if string(prefs[0].UserID) != userID {
		t.Fatalf("result UserID = %q, want %q", prefs[0].UserID, userID)
	}
}

// RESTRICT would block account deletion, and a primary key cannot be set to NULL.
func TestUserPreferenceRepository_OnDeleteUser_CascadesPreferenceRow(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	userID := insertAuthUser(t, ctx)
	cgID := insertCardgroupForUser(t, ctx, userID, "fk-cascade-user-cg")

	repo := repository.NewUserPreferenceRepository(testDB.GORM, slog.New(slog.DiscardHandler))
	if err := repo.UpsertLastViewedCardgroup(ctx, domain.UserID(userID), domain.CardgroupID(cgID)); err != nil {
		t.Fatalf("UpsertLastViewedCardgroup: %v", err)
	}

	if !prefRowExists(t, ctx, userID) {
		t.Fatal("expected user_preferences row to exist before user deletion")
	}

	sqlDB := sqlDBHandle(t)
	if _, err := sqlDB.ExecContext(ctx,
		`DELETE FROM auth.users WHERE id = $1`, userID); err != nil {
		t.Fatalf("delete auth.users %q: %v", userID, err)
	}

	if prefRowExists(t, ctx, userID) {
		t.Fatal("user_preferences row still exists after user deletion: FK is not ON DELETE CASCADE")
	}
}

func TestUserPreferenceRepository_OnDeleteCardgroup_SetsNull(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	userID := insertAuthUser(t, ctx)
	cgID := insertCardgroupForUser(t, ctx, userID, "fk-set-null-cg")

	repo := repository.NewUserPreferenceRepository(testDB.GORM, slog.New(slog.DiscardHandler))
	if err := repo.UpsertLastViewedCardgroup(ctx, domain.UserID(userID), domain.CardgroupID(cgID)); err != nil {
		t.Fatalf("UpsertLastViewedCardgroup: %v", err)
	}

	if !prefRowExists(t, ctx, userID) {
		t.Fatal("expected user_preferences row to exist before cardgroup deletion")
	}

	sqlDB := sqlDBHandle(t)
	if _, err := sqlDB.ExecContext(ctx,
		`DELETE FROM public.cardgroups WHERE id = $1`, cgID); err != nil {
		t.Fatalf("delete cardgroup %q: %v", cgID, err)
	}

	if !prefRowExists(t, ctx, userID) {
		t.Fatal("user_preferences row was deleted after cardgroup deletion: FK is CASCADE, not SET NULL")
	}

	var lastViewedID *string
	if err := sqlDB.QueryRowContext(ctx,
		`SELECT last_viewed_cardgroup_id FROM public.user_preferences WHERE user_id = $1`, userID).
		Scan(&lastViewedID); err != nil {
		t.Fatalf("read last_viewed_cardgroup_id after cardgroup deletion: %v", err)
	}
	if lastViewedID != nil {
		t.Fatalf("last_viewed_cardgroup_id = %q after cardgroup deletion, want NULL", *lastViewedID)
	}
}
