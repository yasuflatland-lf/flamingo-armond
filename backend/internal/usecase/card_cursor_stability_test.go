package usecase

import (
	"context"
	"fmt"
	"sort"
	"testing"

	"backend/internal/domain"
	"backend/internal/repository"
)

type cardWalkRepo struct {
	mockCardRepository
	cards []*domain.Card
}

func (r *cardWalkRepo) FindByID(context.Context, string) (*domain.Card, error) {
	panic("ID cursor must not hydrate a card")
}

func (r *cardWalkRepo) FindPageByCardgroup(
	_ context.Context, cardgroupID string, after *repository.CardCursor, first int, _ *string,
) ([]*domain.Card, error) {
	var rows []*domain.Card
	for _, c := range r.cards {
		if !c.BelongsToCardgroup(domain.CardgroupID(cardgroupID)) {
			continue
		}
		if after == nil || c.ID > after.ID {
			rows = append(rows, c)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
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

func newCardWalkFixture() *cardWalkRepo {
	return &cardWalkRepo{cards: []*domain.Card{
		{ID: "c-e", CardgroupID: "cg1"},
		{ID: "c-c", CardgroupID: "cg1"},
		{ID: "c-a", CardgroupID: "cg1"},
		{ID: "c-d", CardgroupID: "cg1"},
		{ID: "c-b", CardgroupID: "cg1"},
		{ID: "c-foreign", CardgroupID: "cg2"},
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

func TestCardCursorWalk_IDOrderingEmitsEmptyOrderKeys(t *testing.T) {
	t.Parallel()
	uc := newCardWalkUsecase(newCardWalkFixture())
	out := fetchCardWalkPage(t, uc, nil)
	var seen []string
	for page := 0; ; page++ {
		if page >= 3 {
			t.Fatal("walk did not terminate after three pages")
		}
		if out.Ordering != (PageOrdering{OrderBy: "id", Direction: "ASC"}) {
			t.Fatalf("Ordering = %+v, want (id, ASC)", out.Ordering)
		}
		if out.OrderKeys == nil || len(out.OrderKeys) != 0 {
			t.Fatalf("OrderKeys = %v, want an empty map", out.OrderKeys)
		}
		seen = append(seen, cardWalkIDs(out)...)
		if !out.HasNext {
			break
		}
		next := orderedCursor(out.EndCur, out.Ordering, out.OrderKeys[out.EndCur])
		out = fetchCardWalkPage(t, uc, next)
	}
	if want := "[c-a c-b c-c c-d c-e]"; fmt.Sprint(seen) != want {
		t.Fatalf("walk = %v, want %s", seen, want)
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
		"different column":    orderedCursor("c-a", PageOrdering{OrderBy: "due", Direction: "ASC"}, "2026-07-20T12:01:00Z"),
		"different direction": orderedCursor("c-a", PageOrdering{OrderBy: "id", Direction: "DESC"}, ""),
	}
	for name, p := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			uc := newCardWalkUsecase(newCardWalkFixture())
			assertValidationError(t, listCardsWithCursor(uc, p), "after", "cursor does not match the requested ordering")
		})
	}
}
