package usecase

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/rotisserie/eris"

	"backend/internal/domain"
	"backend/internal/repository"
)

type cursorWalkRepo struct {
	rows []*domain.Cardgroup
}

func (r *cursorWalkRepo) FindByID(_ context.Context, id domain.CardgroupID) (*domain.Cardgroup, error) {
	for _, cg := range r.rows {
		if cg.ID == id {
			return cg, nil
		}
	}
	return nil, repository.ErrNotFound
}

func afterInDescTuple(row *domain.Cardgroup, curKey time.Time, curID string) bool {
	if row.UpdatedAt.Equal(curKey) {
		return string(row.ID) < curID
	}
	return row.UpdatedAt.Before(curKey)
}

func (r *cursorWalkRepo) FindPageByOwner(
	_ context.Context,
	ownerID domain.UserID,
	after *repository.CardgroupCursor,
	first int,
	_ *string,
) ([]*domain.Cardgroup, error) {
	owned := make([]*domain.Cardgroup, 0, len(r.rows))
	for _, cg := range r.rows {
		if cg.IsOwnedBy(ownerID) {
			owned = append(owned, cg)
		}
	}
	sort.SliceStable(owned, func(i, j int) bool {
		if !owned[i].UpdatedAt.Equal(owned[j].UpdatedAt) {
			return owned[i].UpdatedAt.After(owned[j].UpdatedAt)
		}
		return owned[i].ID > owned[j].ID
	})

	if after != nil {
		if after.UpdatedAt == nil {
			return nil, eris.New("cursorWalkRepo: after cursor is missing the updated_at column")
		}
		rest := make([]*domain.Cardgroup, 0, len(owned))
		for _, cg := range owned {
			if afterInDescTuple(cg, *after.UpdatedAt, after.ID) {
				rest = append(rest, cg)
			}
		}
		owned = rest
	}
	if first > 0 && len(owned) > first {
		owned = owned[:first]
	}
	return owned, nil
}

func (r *cursorWalkRepo) CountByOwnerMatching(ctx context.Context, ownerID domain.UserID, search *string) (int64, error) {
	var total int64
	for _, cg := range r.rows {
		if cg.IsOwnedBy(ownerID) {
			total++
		}
	}
	return total, nil
}

func (r *cursorWalkRepo) CountByOwnerTx(_ context.Context, _ repository.Tx, _ domain.UserID) (int64, error) {
	return int64(len(r.rows)), nil
}

func (r *cursorWalkRepo) CreateTx(_ context.Context, _ repository.Tx, _ *domain.Cardgroup) error {
	return nil
}

func (r *cursorWalkRepo) AcquireUserCardgroupLockTx(_ context.Context, _ repository.Tx, _ domain.UserID) error {
	return nil
}

func (r *cursorWalkRepo) Update(_ context.Context, _ domain.CardgroupID, _ repository.CardgroupUpdate) (*domain.Cardgroup, error) {
	return nil, nil
}

func (r *cursorWalkRepo) Delete(_ context.Context, _ domain.CardgroupID) error { return nil }

var walkBase = time.Date(2026, 7, 20, 12, 0, 0, 0, time.UTC)

func newCursorWalkFixture() *cursorWalkRepo {
	mk := func(id string, minutesAgo int) *domain.Cardgroup {
		return &domain.Cardgroup{
			ID:        domain.CardgroupID(id),
			OwnerID:   "u1",
			Name:      domain.CardgroupName("Deck " + id),
			CreatedAt: walkBase,
			UpdatedAt: walkBase.Add(-time.Duration(minutesAgo) * time.Minute),
		}
	}
	foreign := mk(cursorForeignID, 3)
	foreign.OwnerID = "u2"
	return &cursorWalkRepo{rows: []*domain.Cardgroup{
		mk(cursorIDA, 1), mk(cursorIDB, 2), mk(cursorIDC, 3), mk(cursorIDD, 4), mk(cursorIDE, 5), foreign,
	}}
}

func walkIDs(out *Connection[*domain.Cardgroup]) []string {
	ids := make([]string, 0, len(out.Items))
	for _, cg := range out.Items {
		ids = append(ids, string(cg.ID))
	}
	return ids
}

func fetchWalkPage(t *testing.T, uc CardgroupUsecase, after *PageCursor) *Connection[*domain.Cardgroup] {
	t.Helper()
	first := 2
	out, err := uc.ListCardgroupsByOwnerConnection(authedCtx("u1"), CardgroupConnectionInput{
		First: &first,
		After: after,
	})
	if err != nil {
		t.Fatalf("unexpected error paging: %v", err)
	}
	return out
}

func newWalkUsecase(repo *cursorWalkRepo) CardgroupUsecase {
	return NewCardgroupUsecase(nil, repo, &mockAdminRoleTxReader{isAdmin: true})
}

func TestCardgroupCursorWalk_OrderKeysCoverEveryReturnedRow(t *testing.T) {
	t.Parallel()

	repo := newCursorWalkFixture()
	out := fetchWalkPage(t, newWalkUsecase(repo), nil)

	if out.Ordering != (PageOrdering{
		OrderBy:   "updated_at",
		Direction: string(repository.SortDesc),
	}) {
		t.Fatalf("Ordering = %+v, want the fixed (updated_at, DESC)", out.Ordering)
	}
	for _, cg := range out.Items {
		got, ok := out.OrderKeys[string(cg.ID)]
		if !ok {
			t.Fatalf("OrderKeys is missing row %q", cg.ID)
		}
		if want := cg.UpdatedAt.UTC().Format(time.RFC3339Nano); got != want {
			t.Fatalf("OrderKeys[%q] = %q, want %q", cg.ID, got, want)
		}
	}
}

// Skipping the ownership check for v2 cursors would reveal whether other users' cardgroups exist.
func TestResolveCardgroupCursor_V2ForeignOwner_ReturnsCursorNotFound(t *testing.T) {
	t.Parallel()

	repo := newCursorWalkFixture()
	uc := newWalkUsecase(repo)

	cur := orderedCursor(cursorForeignID, PageOrdering{OrderBy: "updated_at", Direction: string(repository.SortDesc)}, walkBase.Add(-3*time.Minute).Format(time.RFC3339Nano))
	first := 2
	_, err := uc.ListCardgroupsByOwnerConnection(authedCtx("u1"), CardgroupConnectionInput{
		First: &first,
		After: cur,
	})
	assertValidationError(t, err, "after", "cursor not found")
}

func TestApplyCardgroupOrderKey_UpdatedAt(t *testing.T) {
	t.Parallel()

	c := &repository.CardgroupCursor{ID: cursorIDA}
	if err := applyCardgroupOrderKey(c, walkBase.Format(time.RFC3339Nano)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.UpdatedAt == nil || !c.UpdatedAt.Equal(walkBase) {
		t.Fatalf("applyCardgroupOrderKey must hydrate UpdatedAt, got %+v", c)
	}

	err := applyCardgroupOrderKey(&repository.CardgroupCursor{}, "not-a-timestamp")
	if !errors.Is(err, errCursorKeyMalformed) {
		t.Fatalf("want errCursorKeyMalformed, got %v", err)
	}
}
