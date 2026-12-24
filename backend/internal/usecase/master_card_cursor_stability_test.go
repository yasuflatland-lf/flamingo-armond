package usecase

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/rotisserie/eris"

	"backend/internal/domain"
	"backend/internal/repository"
)

const mcWalkDeckID = "deck-1"

const mcWalkForeignDeckID = "deck-2"

type masterCardWalkRepo struct {
	panicMasterCardRepo

	rows []*domain.MasterCard
}

func (r *masterCardWalkRepo) FindByID(_ context.Context, id string) (*domain.MasterCard, error) {
	for _, c := range r.rows {
		if c.ID == id {
			return c, nil
		}
	}
	return nil, repository.ErrNotFound
}

func mcWalkCursorKey(c *repository.MasterCardCursor) (int, error) {
	if c.Position == nil {
		return 0, eris.New("masterCardWalkRepo: cursor is missing the position column")
	}
	return *c.Position, nil
}

func mcAfterInAscTuple(rowKey int, rowID string, curKey int, curID string) bool {
	if rowKey == curKey {
		return rowID > curID
	}
	return rowKey > curKey
}

func (r *masterCardWalkRepo) FindPageByMasterCardgroup(
	_ context.Context,
	masterCardgroupID string,
	after *repository.MasterCardCursor,
	first int,
	_ *string,
) ([]*domain.MasterCard, error) {
	scoped := make([]*domain.MasterCard, 0, len(r.rows))
	for _, c := range r.rows {
		if c.BelongsToMasterCardgroup(masterCardgroupID) {
			scoped = append(scoped, c)
		}
	}
	sort.SliceStable(scoped, func(i, j int) bool {
		if scoped[i].Position != scoped[j].Position {
			return scoped[i].Position < scoped[j].Position
		}
		return scoped[i].ID < scoped[j].ID
	})

	if after != nil {
		key, err := mcWalkCursorKey(after)
		if err != nil {
			return nil, err
		}
		rest := make([]*domain.MasterCard, 0, len(scoped))
		for _, c := range scoped {
			if mcAfterInAscTuple(c.Position, c.ID, key, after.ID) {
				rest = append(rest, c)
			}
		}
		scoped = rest
	}
	if first > 0 && len(scoped) > first {
		scoped = scoped[:first]
	}
	return scoped, nil
}

func (r *masterCardWalkRepo) CountByMasterCardgroup(ctx context.Context, masterCardgroupID string, search *string) (int64, error) {
	var total int64
	for _, c := range r.rows {
		if c.BelongsToMasterCardgroup(masterCardgroupID) {
			total++
		}
	}
	return total, nil
}

var mcWalkBase = time.Date(2026, 7, 20, 12, 0, 0, 0, time.UTC)

func newMasterCardWalkFixture() *masterCardWalkRepo {
	mk := func(id string, pos int) *domain.MasterCard {
		return &domain.MasterCard{
			ID:                id,
			MasterCardgroupID: mcWalkDeckID,
			CardFace: domain.CardFace{
				Front: domain.CardText("front-" + id),
				Back:  domain.CardText("back-" + id),
			},
			Position:  pos,
			CreatedAt: mcWalkBase,
			UpdatedAt: mcWalkBase,
		}
	}
	foreign := mk("mc-foreign", 3)
	foreign.MasterCardgroupID = mcWalkForeignDeckID
	return &masterCardWalkRepo{rows: []*domain.MasterCard{
		mk("mc-a", 1), mk("mc-b", 2), mk("mc-c", 3), mk("mc-d", 4), mk("mc-e", 5), foreign,
	}}
}

func newMasterCardWalkUsecase(repo *masterCardWalkRepo) MasterCardUsecase {
	deckRepo := &mockMasterCardgroupReadRepo{
		findPublishedByIDFn: func(id string) (*domain.MasterCardgroup, error) {
			return masterCardgroup(id), nil
		},
	}
	return NewMasterCardUsecase(nil, repo, deckRepo, newTestAdminGate(true), newTestLogger())
}

func mcWalkIDs(out *Connection[*domain.MasterCard]) []string {
	ids := make([]string, 0, len(out.Items))
	for _, c := range out.Items {
		ids = append(ids, c.ID)
	}
	return ids
}

func mcFetchWalkPage(t *testing.T, uc MasterCardUsecase, after *PageCursor) *Connection[*domain.MasterCard] {
	t.Helper()
	first := 2
	out, err := uc.ListMasterCards(authedCtx("admin1"), MasterCardConnectionInput{
		MasterCardgroupID: mcWalkDeckID,
		First:             &first,
		After:             after,
	})
	if err != nil {
		t.Fatalf("unexpected error paging: %v", err)
	}
	return out
}

func TestMasterCardCursorWalk_OrderKeysCoverEveryReturnedRow(t *testing.T) {
	t.Parallel()

	out := mcFetchWalkPage(t, newMasterCardWalkUsecase(newMasterCardWalkFixture()), nil)

	if out.Ordering != (PageOrdering{OrderBy: "position", Direction: "ASC"}) {
		t.Fatalf("Ordering = %+v, want the fixed (position, ASC)", out.Ordering)
	}
	for _, c := range out.Items {
		got, ok := out.OrderKeys[c.ID]
		if !ok {
			t.Fatalf("OrderKeys is missing row %q", c.ID)
		}
		if want := strconv.Itoa(c.Position); got != want {
			t.Fatalf("OrderKeys[%q] = %q, want %q", c.ID, got, want)
		}
	}
}

// Skipping the deck check would reveal whether card IDs exist in other decks.
func TestResolveMasterCardCursor_V2ForeignDeck_ReturnsCursorNotFound(t *testing.T) {
	t.Parallel()

	uc := newMasterCardWalkUsecase(newMasterCardWalkFixture())
	cur := orderedCursor("mc-foreign", PageOrdering{OrderBy: "position", Direction: "ASC"}, "3")
	first := 2
	_, err := uc.ListMasterCards(authedCtx("admin1"), MasterCardConnectionInput{
		MasterCardgroupID: mcWalkDeckID,
		First:             &first,
		After:             cur,
	})
	assertValidationError(t, err, "after", "cursor not found")
}

// A zero position would pass the repository's nil check and silently shift the page boundary.
func TestApplyMasterCardOrderKey_Position(t *testing.T) {
	t.Parallel()

	c := &repository.MasterCardCursor{ID: "mc-a"}
	if err := applyMasterCardOrderKey(c, "7"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.Position == nil || *c.Position != 7 {
		t.Fatalf("applyMasterCardOrderKey must hydrate Position, got %+v", c)
	}

	c = &repository.MasterCardCursor{ID: "mc-a"}
	if err := applyMasterCardOrderKey(c, "not-an-integer"); !errors.Is(err, errCursorKeyMalformed) {
		t.Fatalf("a malformed key must be rejected with errCursorKeyMalformed, got %v", err)
	}
	if c.Position != nil {
		t.Fatalf("a rejected key must leave Position unhydrated, got %+v", c)
	}
}

func TestMasterCardConnectionOrderKeys_Position(t *testing.T) {
	t.Parallel()

	card := &domain.MasterCard{
		ID:                "mc-a",
		MasterCardgroupID: mcWalkDeckID,
		Position:          7,
		CreatedAt:         mcWalkBase,
		UpdatedAt:         mcWalkBase.Add(time.Hour),
	}
	repo := &masterCardWalkRepo{rows: []*domain.MasterCard{card}}
	out := mcFetchWalkPage(t, newMasterCardWalkUsecase(repo), nil)
	if got := out.OrderKeys["mc-a"]; got != "7" {
		t.Fatalf("OrderKeys[mc-a] = %q, want %q", got, "7")
	}
}
