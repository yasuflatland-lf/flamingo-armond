package usecase

import (
	"cmp"
	"fmt"
	"slices"
	"testing"
	"time"

	"pgregory.net/rapid"

	"backend/internal/domain"
)

type walkRow struct {
	id    string
	value int
}

type walkCase struct {
	rows, ordered   []walkRow
	first           int
	editAfter       int
	index, newValue int
}

func drawWalk(t *rapid.T, descending bool) walkCase {
	n := rapid.IntRange(1, 20).Draw(t, "rows")
	w := walkCase{first: rapid.IntRange(1, 7).Draw(t, "first")}
	for i := range n {
		w.rows = append(w.rows, walkRow{
			id:    fmt.Sprintf("00000000-0000-4000-8000-%012x", i+1),
			value: rapid.IntRange(1, 4).Draw(t, "value"),
		})
	}
	w.rows = rapid.Permutation(w.rows).Draw(t, "repository order")
	w.ordered = slices.Clone(w.rows)
	slices.SortFunc(w.ordered, func(a, b walkRow) int {
		return cmp.Or(cmp.Compare(a.value, b.value), cmp.Compare(a.id, b.id))
	})
	if descending {
		slices.Reverse(w.ordered)
	}
	if n > w.first && rapid.Bool().Draw(t, "edit") {
		w.editAfter = rapid.IntRange(1, (n-1)/w.first).Draw(t, "after page")
		if rapid.Bool().Draw(t, "edit boundary") {
			boundary := w.ordered[w.editAfter*w.first-1]
			w.index = slices.Index(w.rows, boundary)
		} else {
			w.index = rapid.IntRange(0, n-1).Draw(t, "row")
		}
		old := w.rows[w.index].value
		w.newValue = 1 + (old-1+rapid.IntRange(1, 3).Draw(t, "offset"))%4
	}
	return w
}

func (w walkCase) check(t *rapid.T, got []string) {
	var edited string
	if w.editAfter != 0 {
		edited = w.rows[w.index].id
		got = slices.DeleteFunc(got, func(id string) bool { return id == edited })
	}
	var want []string
	for _, row := range w.ordered {
		if row.id != edited {
			want = append(want, row.id)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("unedited IDs = %v, want %v", got, want)
	}
}

func walkAll[T any](
	t *rapid.T, w walkCase,
	fetch func(after *PageCursor) (*Connection[T], []string),
	edit func(index, value int),
) []string {
	var after *PageCursor
	var ids []string
	// A single edit can cause at most one extra visit.
	for page := 1; page <= len(w.rows)+1; page++ {
		out, batch := fetch(after)
		ids = append(ids, batch...)
		if w.editAfter == 0 {
			if total := mustCountTotal(t, out.CountTotal); total != int64(len(w.rows)) {
				t.Fatalf("page %d: TotalCount = %d, want %d", page, total, len(w.rows))
			}
			if want := page*w.first < len(w.rows); out.HasNext != want {
				t.Fatalf("page %d: HasNext = %v, want %v", page, out.HasNext, want)
			}
		}
		if !out.HasNext {
			if page <= w.editAfter {
				t.Fatalf("walk ended on page %d before scheduled edit", page)
			}
			return ids
		}
		after = orderedCursor(out.EndCur, out.Ordering, out.OrderKeys[out.EndCur])
		if page == w.editAfter {
			edit(w.index, w.newValue)
		}
	}
	t.Fatalf("walk exceeded %d pages", len(w.rows)+1)
	return nil
}

func TestCursorWalk_Property_CardgroupsVisitUneditedRowsOnce(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		w := drawWalk(t, true)
		at := func(value int) time.Time { return walkBase.Add(time.Duration(value) * time.Minute) }
		repo := &cursorWalkRepo{}
		for _, row := range w.rows {
			repo.rows = append(repo.rows, &domain.Cardgroup{ID: domain.CardgroupID(row.id), OwnerID: "u1", UpdatedAt: at(row.value)})
		}
		uc := newWalkUsecase(repo)
		got := walkAll(t, w, func(after *PageCursor) (*Connection[*domain.Cardgroup], []string) {
			out, err := uc.ListCardgroupsByOwnerConnection(authedCtx("u1"), CardgroupConnectionInput{First: &w.first, After: after})
			if err != nil {
				t.Fatal(err)
			}
			return out, walkIDs(out)
		}, func(index, value int) { repo.rows[index].UpdatedAt = at(value) })
		w.check(t, got)
	})
}

func TestCursorWalk_Property_MasterCardsVisitUneditedRowsOnce(t *testing.T) {
	t.Parallel()
	for _, listing := range []string{"admin", "public"} {
		t.Run(listing, func(t *testing.T) {
			rapid.Check(t, func(t *rapid.T) {
				w := drawWalk(t, false)
				repo := &masterCardWalkRepo{}
				for _, row := range w.rows {
					repo.rows = append(repo.rows, &domain.MasterCard{ID: domain.MasterCardID(row.id), MasterCardgroupID: mcWalkDeckID, Position: row.value})
				}
				uc := newMasterCardWalkUsecase(repo)
				list, ctx := uc.ListMasterCards, authedCtx("admin1")
				if listing == "public" {
					list, ctx = uc.ListPublicMasterCards, authedCtx("u1")
				}
				got := walkAll(t, w, func(after *PageCursor) (*Connection[*domain.MasterCard], []string) {
					out, err := list(ctx, MasterCardConnectionInput{MasterCardgroupID: mcWalkDeckID, First: &w.first, After: after})
					if err != nil {
						t.Fatal(err)
					}
					return out, mcWalkIDs(out)
				}, func(index, value int) { repo.rows[index].Position = value })
				w.check(t, got)
			})
		})
	}
}

func TestCursorWalk_LegacyCursorStillPages(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, after string
		fetch       func(*testing.T, *PageCursor) []string
		want        []string
	}{
		{"cardgroups", cursorIDB, func(t *testing.T, after *PageCursor) []string {
			return walkIDs(fetchWalkPage(t, newWalkUsecase(newCursorWalkFixture()), after))
		}, []string{cursorIDC, cursorIDD}},
		{"master cards", cursorIDB, func(t *testing.T, after *PageCursor) []string {
			return mcWalkIDs(mcFetchWalkPage(t, newMasterCardWalkUsecase(newMasterCardWalkFixture()), after))
		}, []string{cursorIDC, cursorIDD}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			after := tc.after
			if got := tc.fetch(t, idCursor(after)); !slices.Equal(got, tc.want) {
				t.Fatalf("page after %q = %v, want %v", after, got, tc.want)
			}
		})
	}
}
