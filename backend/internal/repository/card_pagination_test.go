package repository_test

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
)

func insertCards(t *testing.T, ctx context.Context, repo repository.CardRepository, cgID domain.CardgroupID, n int) []*domain.Card {
	t.Helper()
	cards := make([]*domain.Card, n)
	for i := range cards {
		c := newCard(cgID, fmt.Sprintf("front-%d", i), "back")
		require.NoError(t, repo.Create(ctx, c))
		cards[i] = c
	}
	return cards
}

func TestCardRepository_FindPageByCardgroup_NewestBatchFirstOriginalOrderInside(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	cg := insertCardgroup(t, ctx, insertAuthUser(t, ctx))
	repo := repository.NewCardRepository(testDB.GORM)
	start := time.Date(2026, 7, 20, 1, 2, 3, 123456000, time.UTC)
	var cards []*domain.Card
	for i := range 7 {
		c := newCard(cg.ID, fmt.Sprintf("front-%d", i), "back")
		cards = append(cards, c)
	}
	slices.SortFunc(cards, func(a, b *domain.Card) int { return cmp.Compare(a.ID, b.ID) })
	for i, c := range cards {
		c.CreatedAt = start.Add(time.Duration(i/3) * time.Hour)
		if i >= 3 && i < 6 {
			c.Position = 6 - i
		}
		require.NoError(t, repo.Create(ctx, c))
	}
	want := []string{string(cards[6].ID), string(cards[5].ID), string(cards[4].ID), string(cards[3].ID), string(cards[0].ID), string(cards[1].ID), string(cards[2].ID)}
	var after *repository.CardCursor
	for offset := 0; offset < len(want); offset += 2 {
		page, err := repo.FindPageByCardgroup(ctx, string(cg.ID), after, 2, nil)
		require.NoError(t, err)
		require.Len(t, page, min(2, len(want)-offset))
		for i, c := range page {
			require.Equal(t, domain.CardID(want[offset+i]), c.ID)
		}
		after = cardCursorOf(page[len(page)-1])
	}
}

func TestCardRepository_FindPageByCardgroup_PagesPastDeletedBoundaryCard(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	cg := insertCardgroup(t, ctx, insertAuthUser(t, ctx))
	repo := repository.NewCardRepository(testDB.GORM)
	want := insertCards(t, ctx, repo, cg.ID, 4)
	slices.SortFunc(want, compareCardBatchOrder)
	page, err := repo.FindPageByCardgroup(ctx, string(cg.ID), nil, 2, nil)
	require.NoError(t, err)
	require.Len(t, page, 2)
	after := cardCursorOf(page[1])
	require.NoError(t, repo.Delete(ctx, domain.CardID(after.ID)))
	page, err = repo.FindPageByCardgroup(ctx, string(cg.ID), after, 2, nil)
	require.NoError(t, err)
	require.Len(t, page, 2)
	require.Equal(t, want[2].ID, page[0].ID)
	require.Equal(t, want[3].ID, page[1].ID)
}

func cardCursorOf(c *domain.Card) *repository.CardCursor {
	return &repository.CardCursor{ID: string(c.ID), CreatedAt: c.CreatedAt, Position: c.Position}
}
