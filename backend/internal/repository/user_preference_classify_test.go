package repository

// White-box tests for classifyUserPreferenceCardgroupFKError. Tests live in
// the same package because the function is unexported. All assertions use
// fabricated *pgconn.PgError values — no live DB required.

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"backend/internal/domain"
)

func TestClassifyUserPreferenceCardgroupFKError_NotAFKViolation(t *testing.T) {
	t.Parallel()
	pgErr := &pgconn.PgError{Code: "23505"} // unique_violation
	if got := classifyUserPreferenceCardgroupFKError(pgErr); got != nil {
		t.Fatalf("expected nil for non-FK error, got %v", got)
	}
}

func TestClassifyUserPreferenceCardgroupFKError_NonPgError(t *testing.T) {
	t.Parallel()
	if got := classifyUserPreferenceCardgroupFKError(errors.New("boom")); got != nil {
		t.Fatalf("expected nil for non-pg error, got %v", got)
	}
}

func TestClassifyUserPreferenceCardgroupFKError_NilError(t *testing.T) {
	t.Parallel()
	if got := classifyUserPreferenceCardgroupFKError(nil); got != nil {
		t.Fatalf("expected nil for nil input, got %v", got)
	}
}

// TestClassifyUserPreferenceCardgroupFKError_LastViewedConstraint verifies that
// a 23503 violation on the last_viewed_cardgroup_id FK maps to
// ErrCardgroupNotFound and also satisfies the joined ErrNotFound sentinel.
func TestClassifyUserPreferenceCardgroupFKError_LastViewedConstraint(t *testing.T) {
	t.Parallel()
	pgErr := &pgconn.PgError{
		Code:           "23503",
		ConstraintName: "user_preferences_last_viewed_cardgroup_id_fkey",
	}
	got := classifyUserPreferenceCardgroupFKError(pgErr)
	if !errors.Is(got, ErrCardgroupNotFound) {
		t.Fatalf("expected ErrCardgroupNotFound, got %v", got)
	}
	if !errors.Is(got, ErrNotFound) {
		t.Fatalf("expected joined ErrNotFound to also match, got %v", got)
	}
}

func TestClassifyUserPreferenceCardgroupFKError_MalformedCardgroupID(t *testing.T) {
	t.Parallel()
	got := classifyUserPreferenceCardgroupFKError(&pgconn.PgError{Code: "22P02"})
	if !errors.Is(got, ErrCardgroupNotFound) {
		t.Fatalf("expected ErrCardgroupNotFound, got %v", got)
	}
	if !errors.Is(got, ErrNotFound) {
		t.Fatalf("expected joined ErrNotFound to also match, got %v", got)
	}
}

// TestClassifyUserPreferenceCardgroupFKError_UnknownConstraint verifies that a
// 23503 on an unrelated constraint returns nil so the caller falls through to
// eris.Wrap rather than swallowing the violation.
func TestClassifyUserPreferenceCardgroupFKError_UnknownConstraint(t *testing.T) {
	t.Parallel()
	pgErr := &pgconn.PgError{
		Code:           "23503",
		ConstraintName: "user_preferences_user_id_fkey",
	}
	if got := classifyUserPreferenceCardgroupFKError(pgErr); got != nil {
		t.Fatalf("expected nil for unknown FK constraint, got %v", got)
	}
}

// TestToDomainUserPreference_LearnDisplayMode verifies that toDomainUserPreference
// maps a stored learn_display_mode string to the correct domain constant, and that
// an empty or unknown column value leaves the mode unset so that
// EffectiveLearnDisplayMode returns DefaultLearnDisplayMode.
// No live DB required — only the mapping function is exercised.
func TestToDomainUserPreference_LearnDisplayMode(t *testing.T) {
	t.Parallel()
	discard := slog.New(slog.DiscardHandler)
	got := toDomainUserPreference(context.Background(), discard, gormUserPreference{
		UserID:           "u1",
		LearnDisplayMode: "always_visible",
	})
	if got.LearnDisplayMode != domain.LearnDisplayAlwaysVisible {
		t.Fatalf("got %q, want always_visible", got.LearnDisplayMode)
	}
	gotEmpty := toDomainUserPreference(context.Background(), discard, gormUserPreference{UserID: "u1"})
	require.Equal(t, domain.LearnDisplayMode(""), gotEmpty.LearnDisplayMode)
	require.Equal(t, domain.DefaultLearnDisplayMode, gotEmpty.EffectiveLearnDisplayMode())
}

// TestToDomainUserPreference_NewCardRatioAboveCapStaysUnset pins the
// read-path normalization of ratios above the 80% cap. Such ratios could pass
// the previous loose CHECK but ParseNewCardRatio rejects them, so the mapper
// leaves the ratio unset. Accepted stored ratios remain unchanged.
func TestToDomainUserPreference_NewCardRatioAboveCapStaysUnset(t *testing.T) {
	t.Parallel()

	discard := slog.New(slog.DiscardHandler)
	got := toDomainUserPreference(context.Background(), discard, gormUserPreference{
		UserID:          "u1",
		NewCardRatioNum: 19,
		NewCardRatioDen: 20,
	})
	require.True(t, got.NewCardRatio.IsZero())
	require.Equal(t, domain.DefaultNewCardRatio, got.EffectiveNewCardRatio())

	kept := toDomainUserPreference(context.Background(), discard, gormUserPreference{
		UserID:          "u1",
		NewCardRatioNum: 3,
		NewCardRatioDen: 10,
	})
	if kept.NewCardRatio.Numerator() != 3 || kept.NewCardRatio.Denominator() != 10 {
		t.Fatalf("stored 3/10 (accepted): got %d/%d, want 3/10 preserved",
			kept.NewCardRatio.Numerator(), kept.NewCardRatio.Denominator())
	}
}

func TestToDomainUserPreference_RejectedDisplayModeLogsWarn(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	got := toDomainUserPreference(context.Background(), logger, gormUserPreference{UserID: "u1", LearnDisplayMode: "unknown"})
	line := buf.String()
	require.Contains(t, line, `"msg":"repository: user preference: stored learn display mode rejected"`)
	require.Equal(t, 1, strings.Count(line, "\n"))
	require.Contains(t, line, `"level":"WARN"`)
	require.Contains(t, line, `"user_id":"u1"`)
	require.Contains(t, line, `"learn_display_mode":"unknown"`)
	require.Empty(t, got.LearnDisplayMode)
	require.Equal(t, domain.DefaultLearnDisplayMode, got.EffectiveLearnDisplayMode())
}

func TestToDomainUserPreference_UnsetDisplayModeLogsNothing(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	got := toDomainUserPreference(context.Background(), logger, gormUserPreference{UserID: "u1", NewCardRatioNum: 3, NewCardRatioDen: 10})
	require.Empty(t, buf.String())
	require.Empty(t, got.LearnDisplayMode)
	require.Equal(t, domain.DefaultLearnDisplayMode, got.EffectiveLearnDisplayMode())
}

// TestToDomainUserPreference_NewCardRatioNonDivisibleDenominator
// pins the read-path behavior for the divisibility rule: a legacy row storing 3/7
// could pass the previous loose column CHECK but is rejected by
// domain.ParseNewCardRatio, so toDomainUserPreference leaves the ratio unset
// and EffectiveNewCardRatio returns DefaultNewCardRatio.
func TestToDomainUserPreference_NewCardRatioNonDivisibleDenominator(t *testing.T) {
	t.Parallel()
	got := toDomainUserPreference(context.Background(), slog.New(slog.DiscardHandler), gormUserPreference{UserID: "u1", NewCardRatioNum: 3, NewCardRatioDen: 7})
	require.True(t, got.NewCardRatio.IsZero())
	require.Equal(t, domain.DefaultNewCardRatio, got.EffectiveNewCardRatio())
}

// TestToDomainUserPreference_RejectedRatioLogsWarn pins the read-path WARN: a
// stored ratio the value object rejects stays unset and resolves to DefaultNewCardRatio,
// but the offending pair now appears in the log instead of vanishing silently.
func TestToDomainUserPreference_RejectedRatioLogsWarn(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn}))

	got := toDomainUserPreference(context.Background(), logger, gormUserPreference{
		UserID:          "11111111-1111-1111-1111-111111111111",
		NewCardRatioNum: 19,
		NewCardRatioDen: 20,
	})
	require.True(t, got.NewCardRatio.IsZero())
	require.Equal(t, domain.DefaultNewCardRatio, got.EffectiveNewCardRatio())

	line := buf.String()
	if gotLines := strings.Split(strings.TrimSpace(line), "\n"); len(gotLines) != 1 {
		t.Fatalf("expected exactly one WARN line, got %d: %s", len(gotLines), line)
	}
	for _, want := range []string{
		"stored new card ratio rejected",
		`"new_card_ratio_num":19`,
		`"new_card_ratio_den":20`,
		`"user_id":"11111111-1111-1111-1111-111111111111"`,
		"error_chain",
	} {
		if !strings.Contains(line, want) {
			t.Fatalf("WARN line missing %q; got: %s", want, line)
		}
	}
}

// TestToDomainUserPreference_AcceptedRatioLogsNothing is the negative half: a
// ratio the value object accepts must not produce a log line at all.
func TestToDomainUserPreference_AcceptedRatioLogsNothing(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn}))

	got := toDomainUserPreference(context.Background(), logger, gormUserPreference{
		UserID:          "22222222-2222-2222-2222-222222222222",
		NewCardRatioNum: 3,
		NewCardRatioDen: 10,
	})
	if got.NewCardRatio.Numerator() != 3 || got.NewCardRatio.Denominator() != 10 {
		t.Fatalf("got %d/%d, want 3/10",
			got.NewCardRatio.Numerator(), got.NewCardRatio.Denominator())
	}
	if buf.Len() != 0 {
		t.Fatalf("expected no log output for an accepted ratio, got: %s", buf.String())
	}
}

// TestToDomainUserPreference_UnsetRatioLogsNothing protects the legacy zero
// sentinel from generating a WARN on every read of a row without a set ratio.
func TestToDomainUserPreference_UnsetRatioLogsNothing(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn}))

	got := toDomainUserPreference(context.Background(), logger, gormUserPreference{
		UserID: "33333333-3333-3333-3333-333333333333",
	})
	require.True(t, got.NewCardRatio.IsZero())
	require.Equal(t, domain.DefaultNewCardRatio, got.EffectiveNewCardRatio())
	if buf.Len() != 0 {
		t.Fatalf("expected no log output for an unset ratio, got: %s", buf.String())
	}
}
