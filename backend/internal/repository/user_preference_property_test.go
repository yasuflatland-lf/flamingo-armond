package repository_test

import (
	"errors"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"backend/internal/domain"
	"backend/internal/repository"
)

func TestUserPreferenceRepository_Property_SettingsAreIndependent(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	repo := repository.NewUserPreferenceRepository(testDB.GORM, slog.New(slog.DiscardHandler))
	modes := rapid.SampledFrom([]domain.LearnDisplayMode{domain.LearnDisplayFlipToReveal, domain.LearnDisplayAlwaysVisible})
	operations := rapid.SampledFrom([]string{"own deck", "other user's deck", "missing deck", "mode", "ratio"})

	type settings struct {
		exists     bool
		lastViewed *domain.CardgroupID
		mode       domain.LearnDisplayMode
		ratio      domain.NewCardRatio
	}

	rapid.Check(t, func(rt *rapid.T) {
		users := []string{insertAuthUser(t, ctx), insertAuthUser(t, ctx)}
		var decks [2]domain.CardgroupID
		var want [2]settings
		for i, user := range users {
			decks[i] = domain.CardgroupID(insertCardgroupForUser(t, ctx, user, "deck"))
			want[i] = settings{mode: domain.DefaultLearnDisplayMode, ratio: domain.DefaultNewCardRatio}
		}

		steps := rapid.IntRange(1, 15).Draw(rt, "steps")
		for step := range steps {
			i := rapid.IntRange(0, 1).Draw(rt, "user")
			user := users[i]
			switch op := operations.Draw(rt, "operation"); op {
			case "own deck":
				require.NoError(rt, repo.UpsertLastViewedCardgroup(ctx, domain.UserID(user), decks[i]))
				want[i].lastViewed = &decks[i]
				want[i].exists = true
			case "other user's deck", "missing deck":
				deck := decks[1-i]
				if op == "missing deck" {
					deck = domain.CardgroupID(uuid.NewString())
				}
				err := repo.UpsertLastViewedCardgroup(ctx, domain.UserID(user), deck)
				require.True(rt, errors.Is(err, repository.ErrCardgroupNotFound), "got %v", err)
				require.True(rt, errors.Is(err, repository.ErrNotFound), "got %v", err)
			case "mode":
				mode := modes.Draw(rt, "mode")
				require.NoError(rt, repo.UpsertLearnDisplayMode(ctx, domain.UserID(user), mode.String()))
				want[i].mode = mode
				want[i].exists = true
			case "ratio":
				den := rapid.SampledFrom([]int{2, 4, 5, 10, 20}).Draw(rt, "denominator")
				num := rapid.IntRange(1, den*4/5).Draw(rt, "numerator")
				ratio, err := domain.ParseNewCardRatio(num, den)
				require.NoError(rt, err)
				require.NoError(rt, repo.UpsertNewCardRatio(ctx, domain.UserID(user), ratio.Numerator(), ratio.Denominator()))
				want[i].ratio = ratio
				want[i].exists = true
			}

			rows, err := repo.FindByUserIDs(ctx, users)
			require.NoError(rt, err)
			got := make(map[string]*domain.UserPreference, len(rows))
			for _, row := range rows {
				got[string(row.UserID)] = row
			}
			require.Len(rt, got, len(rows))
			for j, id := range users {
				row, exists := got[id]
				require.Equal(rt, want[j].exists, exists, "step %d, user %d", step, j)
				if exists {
					require.Equal(rt, want[j].lastViewed, row.LastViewedCardgroupID)
					require.Equal(rt, want[j].mode, row.LearnDisplayMode)
					require.Equal(rt, want[j].ratio, row.NewCardRatio)
					delete(got, id)
				}
			}
			require.Empty(rt, got)
		}
	})
}
