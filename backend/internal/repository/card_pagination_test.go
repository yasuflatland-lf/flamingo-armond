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
	want := []string{cards[6].ID, cards[5].ID, cards[4].ID, cards[3].ID, cards[0].ID, cards[1].ID, cards[2].ID}
	var after *repository.CardCursor
	for offset := 0; offset < len(want); offset += 2 {
		page, err := repo.FindPageByCardgroup(ctx, string(cg.ID), after, 2, nil)
		require.NoError(t, err)
		require.Len(t, page, min(2, len(want)-offset))
		for i, c := range page {
			require.Equal(t, want[offset+i], c.ID)
		}
		after = cardCursorOf(page[len(page)-1])
	}
}

func TestCardRepository_FindPageByCardgroup_PagesPastDeletedBoundaryCard(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	cg := insertCardgroup(t, ctx, insertAuthUser(t, ctx))
	repo := repository.NewCardRepository(testDB.GORM)
	want := sortByBatchOrder(insertCards(t, ctx, repo, cg.ID, 4))
	page, err := repo.FindPageByCardgroup(ctx, string(cg.ID), nil, 2, nil)
	require.NoError(t, err)
	require.Len(t, page, 2)
	after := cardCursorOf(page[1])
	require.NoError(t, repo.Delete(ctx, after.ID))
	page, err = repo.FindPageByCardgroup(ctx, string(cg.ID), after, 2, nil)
	require.NoError(t, err)
	require.Len(t, page, 2)
	require.Equal(t, want[2].ID, page[0].ID)
	require.Equal(t, want[3].ID, page[1].ID)
}

func TestCardRepository_FindPageByCardgroup_EmptyGroup(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)

	got, err := repo.FindPageByCardgroup(
		ctx, string(cg.ID), nil, 10, nil,
	)
	require.NoError(t, err)
	total, err := repo.CountByCardgroup(ctx, string(cg.ID), nil)
	require.NoError(t, err)
	require.Equal(t, int64(0), total)
	require.NotNil(t, got)
	require.Empty(t, got)
}

func TestCardRepository_FindPageByCardgroup_SinglePage(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)

	insertCards(t, ctx, repo, cg.ID, 3)

	got, err := repo.FindPageByCardgroup(
		ctx, string(cg.ID), nil, 10, nil,
	)
	require.NoError(t, err)
	total, err := repo.CountByCardgroup(ctx, string(cg.ID), nil)
	require.NoError(t, err)
	require.Equal(t, int64(3), total)
	require.Len(t, got, 3)
}

func TestCardRepository_FindPageByCardgroup_TotalCountIsScopedToCardgroup(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg1 := insertCardgroup(t, ctx, ownerID)
	cg2 := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)

	insertCards(t, ctx, repo, cg1.ID, 3)
	insertCards(t, ctx, repo, cg2.ID, 5)

	_, err := repo.FindPageByCardgroup(
		ctx, string(cg1.ID), nil, 10, nil,
	)
	require.NoError(t, err)
	total, err := repo.CountByCardgroup(ctx, string(cg1.ID), nil)
	require.NoError(t, err)
	require.Equal(t, int64(3), total)

	_, err = repo.FindPageByCardgroup(
		ctx, string(cg2.ID), nil, 10, nil,
	)
	require.NoError(t, err)
	total, err = repo.CountByCardgroup(ctx, string(cg2.ID), nil)
	require.NoError(t, err)
	require.Equal(t, int64(5), total)
}

func TestCardRepository_FindPageByCardgroup_ZeroPageReturnsTotal(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)

	insertCards(t, ctx, repo, cg.ID, 5)

	cards, err := repo.FindPageByCardgroup(
		ctx, string(cg.ID), nil, 0, nil,
	)
	require.NoError(t, err)
	total, err := repo.CountByCardgroup(ctx, string(cg.ID), nil)
	require.NoError(t, err)
	require.NotNil(t, cards)
	require.Len(t, cards, 0)
	require.Equal(t, int64(5), total)
}

func TestCardRepo_FindPageByCardgroup_Search_WithAfter(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)

	matchingFronts := []string{"front-apple-0", "front-apple-1", "front-apple-2"}
	matching := make([]*domain.Card, 3)
	for i, front := range matchingFronts {
		c := newCard(cg.ID, front, "back")
		require.NoError(t, repo.Create(ctx, c))
		matching[i] = c
	}

	nonMatching := make([]*domain.Card, 2)
	for i, front := range []string{"front-cherry", "front-banana"} {
		c := newCard(cg.ID, front, "back")
		require.NoError(t, repo.Create(ctx, c))
		nonMatching[i] = c
	}

	matching = sortByBatchOrder(matching)

	search := "apple"

	page1, err := repo.FindPageByCardgroup(
		ctx, string(cg.ID), nil,
		3,

		&search,
	)
	require.NoError(t, err)
	total1, err := repo.CountByCardgroup(ctx, string(cg.ID), &search)
	require.NoError(t, err)
	require.Equal(t, int64(3), total1, "totalCount must count only matching cards")
	require.Len(t, page1, 3)
	require.True(t, len(page1) > 2, "page 1 should signal hasNextPage=true")
	page1 = page1[:2]

	require.Equal(t, matching[0].ID, page1[0].ID)
	require.Equal(t, matching[1].ID, page1[1].ID)

	for _, c := range page1 {
		for _, nm := range nonMatching {
			require.NotEqual(t, nm.ID, c.ID,
				"non-matching card %s must not appear in page 1", nm.ID)
		}
	}

	last1 := page1[len(page1)-1]
	cursor := cardCursorOf(last1)

	page2, err := repo.FindPageByCardgroup(
		ctx, string(cg.ID), cursor,
		3,

		&search,
	)
	require.NoError(t, err)
	total2, err := repo.CountByCardgroup(ctx, string(cg.ID), &search)
	require.NoError(t, err)
	require.Equal(t, int64(3), total2, "totalCount must still be 3 on page 2")
	require.Len(t, page2, 1, "page 2 must return exactly 1 matching card")
	require.Equal(t, matching[2].ID, page2[0].ID)
	require.False(t, len(page2) > 2, "page 2 should signal hasNextPage=false")

	for _, c := range page2 {
		for _, nm := range nonMatching {
			require.NotEqual(t, nm.ID, c.ID,
				"non-matching card %s must not appear in page 2", nm.ID)
		}
	}
}

func TestCardRepo_FindPageByCardgroup_EmptySearchTreatedAsNil(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)

	insertCards(t, ctx, repo, cg.ID, 3)

	whitespace := "   "
	got, err := repo.FindPageByCardgroup(
		ctx, string(cg.ID), nil, 100,
		&whitespace,
	)
	require.NoError(t, err)
	total, err := repo.CountByCardgroup(ctx, string(cg.ID), &whitespace)
	require.NoError(t, err)
	require.Equal(t, int64(3), total,
		"all-whitespace search must NOT filter totalCount (treated as no search)")
	require.Len(t, got, 3,
		"all-whitespace search must NOT filter the page (treated as no search)")
}

func cardCursorOf(c *domain.Card) *repository.CardCursor {
	return &repository.CardCursor{ID: c.ID, CreatedAt: c.CreatedAt, Position: c.Position}
}

func sortByBatchOrder(cards []*domain.Card) []*domain.Card {
	out := slices.Clone(cards)
	slices.SortFunc(out, func(a, b *domain.Card) int {
		return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(a.Position, b.Position), cmp.Compare(a.ID, b.ID))
	})
	return out
}
