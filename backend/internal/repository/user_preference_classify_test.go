package repository

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"backend/internal/domain"
)

func TestToDomainUserPreference_Property_WarnsOncePerRejectedField(t *testing.T) {
	t.Parallel()
	modes := rapid.OneOf(
		rapid.SampledFrom([]string{"", "always_visible", "flip_to_reveal"}),
		rapid.String(),
	)
	type ratioPair struct{ num, den int }
	ratios := rapid.OneOf(
		rapid.Just(ratioPair{}),
		rapid.SampledFrom([]ratioPair{{1, 2}, {3, 10}, {4, 5}, {6, 20}}),
		rapid.Custom(func(rt *rapid.T) ratioPair {
			return ratioPair{
				rapid.IntRange(-3, 25).Draw(rt, "numerator"),
				rapid.IntRange(-3, 25).Draw(rt, "denominator"),
			}
		}),
	)

	rapid.Check(t, func(rt *rapid.T) {
		mode := modes.Draw(rt, "mode")
		pair := ratios.Draw(rt, "ratio")
		row := gormUserPreference{
			UserID:           "u1",
			LearnDisplayMode: mode,
			NewCardRatioNum:  pair.num,
			NewCardRatioDen:  pair.den,
		}
		var buf bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&buf, nil))
		got := toDomainUserPreference(t.Context(), logger, row)

		wantMode, modeErr := domain.ParseLearnDisplayMode(mode)
		wantRatio, ratioErr := domain.ParseNewCardRatio(pair.num, pair.den)
		var wantModeWarnings, wantRatioWarnings int
		if modeErr != nil && mode != "" {
			wantModeWarnings = 1
		}
		if ratioErr != nil && pair != (ratioPair{}) {
			wantRatioWarnings = 1
		}
		if modeErr != nil {
			wantMode = ""
		}
		if ratioErr != nil {
			wantRatio = domain.NewCardRatio{}
		}
		require.Equal(rt, wantMode, got.LearnDisplayMode)
		require.Equal(rt, wantRatio, got.NewCardRatio)
		require.Equal(rt, domain.UserID(row.UserID), got.UserID)

		var modeWarnings, ratioWarnings int
		lines := bufio.NewScanner(&buf)
		for lines.Scan() {
			var entry map[string]any
			require.NoError(rt, json.Unmarshal(lines.Bytes(), &entry))
			require.Equal(rt, "WARN", entry["level"])
			require.Equal(rt, row.UserID, entry["user_id"])
			require.NotEmpty(rt, entry["error_chain"])
			if _, ok := entry["learn_display_mode"]; ok {
				modeWarnings++
				require.Equal(rt, "repository: user preference: stored learn display mode rejected", entry["msg"])
				require.Equal(rt, mode, entry["learn_display_mode"])
				require.NotContains(rt, entry, "new_card_ratio_num")
				require.NotContains(rt, entry, "new_card_ratio_den")
			} else {
				ratioWarnings++
				require.Equal(rt, "repository: user preference: stored new card ratio rejected", entry["msg"])
				require.Equal(rt, float64(pair.num), entry["new_card_ratio_num"])
				require.Equal(rt, float64(pair.den), entry["new_card_ratio_den"])
			}
		}
		require.NoError(rt, lines.Err())
		require.Equal(rt, wantModeWarnings, modeWarnings)
		require.Equal(rt, wantRatioWarnings, ratioWarnings)
	})
}

// Stored ratios can exceed the 80% cap if the database CHECK is too permissive.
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

// A permissive database CHECK can admit 3/7 despite the divisibility rule.
func TestToDomainUserPreference_NewCardRatioNonDivisibleDenominator(t *testing.T) {
	t.Parallel()
	got := toDomainUserPreference(context.Background(), slog.New(slog.DiscardHandler), gormUserPreference{UserID: "u1", NewCardRatioNum: 3, NewCardRatioDen: 7})
	require.True(t, got.NewCardRatio.IsZero())
	require.Equal(t, domain.DefaultNewCardRatio, got.EffectiveNewCardRatio())
}
