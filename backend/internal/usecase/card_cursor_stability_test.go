package usecase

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

type cardWalkRepo struct {
	mockCardRepository
	cards []*domain.Card
}

func (r *cardWalkRepo) FindByID(context.Context, string) (*domain.Card, error) {
	panic("Card cursor must not hydrate a card")
}

func (r *cardWalkRepo) FindPageByCardgroup(
	_ context.Context, cardgroupID string, after *repository.CardCursor, first int, _ *string,
) ([]*domain.Card, error) {
	compare := func(a, b *domain.Card) int {
		return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(a.Position, b.Position), cmp.Compare(a.ID, b.ID))
	}
	var boundary *domain.Card
	if after != nil {
		boundary = &domain.Card{CreatedAt: after.CreatedAt, Position: after.Position, ID: after.ID}
	}
	var rows []*domain.Card
	for _, c := range r.cards {
		if !c.BelongsToCardgroup(domain.CardgroupID(cardgroupID)) {
			continue
		}
		if boundary == nil || compare(c, boundary) > 0 {
			rows = append(rows, c)
		}
	}
	slices.SortFunc(rows, compare)
	if len(rows) > first {
		rows = rows[:first]
	}
	return rows, nil
}

func (r *cardWalkRepo) CountByCardgroup(ctx context.Context, cardgroupID string, search *string) (int64, error) {
	var total int64
	for _, c := range r.cards {
		if c.BelongsToCardgroup(domain.CardgroupID(cardgroupID)) {
			total++
		}
	}
	return total, nil
}

const (
	cardWalkA = "00000000-0000-4000-8000-00000000000a"
	cardWalkB = "00000000-0000-4000-8000-00000000000b"
	cardWalkC = "00000000-0000-4000-8000-00000000000c"
	cardWalkD = "00000000-0000-4000-8000-00000000000d"
	cardWalkE = "00000000-0000-4000-8000-00000000000e"
)

func newCardWalkFixture() *cardWalkRepo {
	now := time.Date(2026, 7, 20, 1, 2, 3, 123456000, time.UTC)
	old := now.Add(-time.Hour)
	return &cardWalkRepo{cards: []*domain.Card{
		{ID: cardWalkE, CardgroupID: "cg1", CreatedAt: now, Position: 1},
		{ID: cardWalkC, CardgroupID: "cg1", CreatedAt: now, Position: 2},
		{ID: cardWalkA, CardgroupID: "cg1", CreatedAt: old, Position: 0},
		{ID: cardWalkD, CardgroupID: "cg1", CreatedAt: now, Position: 2},
		{ID: cardWalkB, CardgroupID: "cg1", CreatedAt: old, Position: 0},
		{ID: "00000000-0000-4000-8000-00000000000f", CardgroupID: "cg2"},
	}}
}

func newCardWalkUsecase(repo *cardWalkRepo) CardUsecase {
	return NewCardUsecase(repo,
		&mockCardgroupRepoForCard{findResult: &domain.Cardgroup{ID: "cg1", OwnerID: "u1"}},
		newTestLogger(),
	)
}

func cardWalkIDs(out *Connection[*domain.Card]) []string {
	ids := make([]string, 0, len(out.Items))
	for _, c := range out.Items {
		ids = append(ids, c.ID)
	}
	return ids
}

func fetchCardWalkPage(t *testing.T, uc CardUsecase, after *PageCursor) *Connection[*domain.Card] {
	t.Helper()
	out, err := uc.ListCardsByCardgroupConnection(authedCtx("u1"), CardConnectionInput{
		CardgroupID: "cg1", First: intPtr(2), After: after,
	})
	if err != nil {
		t.Fatalf("unexpected error paging: %v", err)
	}
	return out
}

func TestCardCursorWalk_EmitsBatchOrderKeys(t *testing.T) {
	t.Parallel()
	uc := newCardWalkUsecase(newCardWalkFixture())
	out := fetchCardWalkPage(t, uc, nil)
	var seen []string
	for page := 0; ; page++ {
		if page >= 3 {
			t.Fatal("walk did not terminate after three pages")
		}
		require.Equal(t, cardOrdering, out.Ordering)
		require.Len(t, out.OrderKeys, len(out.Items))
		for _, c := range out.Items {
			require.Equal(t, fmt.Sprintf("%s,%d", c.CreatedAt.Format(time.RFC3339Nano), c.Position), out.OrderKeys[c.ID])
		}
		seen = append(seen, cardWalkIDs(out)...)
		if !out.HasNext {
			break
		}
		next := orderedCursor(out.EndCur, out.Ordering, out.OrderKeys[out.EndCur])
		out = fetchCardWalkPage(t, uc, next)
	}
	if want := []string{cardWalkE, cardWalkC, cardWalkD, cardWalkA, cardWalkB}; !slices.Equal(seen, want) {
		t.Fatalf("walk = %v, want %v", seen, want)
	}
}

func listCardsWithCursor(uc CardUsecase, cur *PageCursor) error {
	_, err := uc.ListCardsByCardgroupConnection(authedCtx("u1"), CardConnectionInput{
		CardgroupID: "cg1", First: intPtr(2), After: cur,
	})
	return err
}

func TestResolveCardCursor_V2OrderingMismatch_ReturnsBadUserInput(t *testing.T) {
	t.Parallel()
	cases := map[string]*PageCursor{
		"different column":           orderedCursor(cardWalkA, PageOrdering{OrderBy: "due", Direction: "ASC"}, "2026-07-20T12:01:00Z"),
		"different direction":        orderedCursor(cardWalkA, PageOrdering{OrderBy: "created_at,position", Direction: "DESC,DESC,ASC"}, ""),
		"mismatch before invalid ID": orderedCursor("abc", PageOrdering{OrderBy: "id", Direction: "DESC"}, ""),
	}
	for name, p := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			uc := newCardWalkUsecase(newCardWalkFixture())
			assertValidationError(t, listCardsWithCursor(uc, p), "after", "cursor does not match the requested ordering")
		})
	}
}
