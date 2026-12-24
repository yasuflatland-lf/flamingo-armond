package repository_test

import (
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"backend/internal/domain"
	"backend/internal/repository"
)

func TestCardRepository_DeleteByIDs_Property_DeletesOnlyOwnRequestedCards(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	repo := repository.NewCardRepository(testDB.GORM)

	rapid.Check(t, func(rt *rapid.T) {
		users := []string{insertAuthUser(t, ctx), insertAuthUser(t, ctx)}
		var decks [2]string
		want := [2]map[string]bool{{}, {}}
		var candidates []string
		for i, user := range users {
			cg := insertCardgroup(t, ctx, user)
			decks[i] = string(cg.ID)
			count := rapid.IntRange(0, 5).Draw(rt, "cards")
			for j := range count {
				card := newCard(cg.ID, fmt.Sprintf("front-%d", j), "back")
				require.NoError(rt, repo.Create(ctx, card))
				want[i][string(card.ID)] = true
				candidates = append(candidates, string(card.ID))
			}
		}
		for range rapid.IntRange(0, 3).Draw(rt, "missing") {
			candidates = append(candidates, uuid.NewString())
		}
		var requested []domain.CardID
		for _, id := range candidates {
			for range rapid.IntRange(0, 2).Draw(rt, "copies") {
				requested = append(requested, domain.CardID(id))
			}
		}
		requested = rapid.Permutation(requested).Draw(rt, "request")

		before := len(want[0])
		for _, id := range requested {
			delete(want[0], string(id))
		}
		affected, err := repo.DeleteByIDs(ctx, domain.UserID(users[0]), requested)
		require.NoError(rt, err)
		require.Equal(rt, int64(before-len(want[0])), affected)

		for i, deck := range decks {
			rows, err := repo.FindPageByCardgroup(ctx, domain.CardgroupID(deck), nil, 100, nil)
			require.NoError(rt, err)
			require.Len(rt, rows, len(want[i]))
			got := make(map[string]bool)
			for _, card := range rows {
				got[string(card.ID)] = true
			}
			require.Equal(rt, want[i], got)
		}
	})
}
