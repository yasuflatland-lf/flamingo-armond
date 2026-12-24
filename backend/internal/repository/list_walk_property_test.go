package repository_test

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"backend/internal/domain"
	"backend/internal/repository"
)

func TestListWalk_Property_MatchesModel(t *testing.T) {
	t.Parallel()
	t.Run("cards", checkCardWalk)
	t.Run("decks", checkDeckWalk)
	t.Run("master cards", checkMasterCardWalk)
	t.Run("published catalog", func(t *testing.T) { checkCatalogWalk(t, true) })
	t.Run("admin catalog", func(t *testing.T) { checkCatalogWalk(t, false) })
	t.Run("users", checkUserWalk)
}

type listWalk[T, C any] struct {
	rows    []T
	tag     string
	id      func(T) string
	columns func(T) []string
	compare func(T, T) int
	cursor  func(T) *C
	page    func(context.Context, *C, int, *string) ([]T, error)
	count   func(context.Context, *string) (int64, error)
}

func (l listWalk[T, C]) matches(term string) []T {
	needle := strings.ToLower(strings.TrimSpace(term))
	var matches []T
	for _, row := range l.rows {
		for _, col := range l.columns(row) {
			if needle == "" || strings.Contains(strings.ToLower(col), needle) {
				matches = append(matches, row)
				break
			}
		}
	}
	return matches
}

func (l listWalk[T, C]) check(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	slices.SortFunc(l.rows, l.compare)
	own := make(map[string]bool)
	var columns []string
	for _, row := range l.rows {
		own[l.id(row)] = true
		columns = append(columns, l.columns(row)...)
	}
	check := func(t require.TestingT, term string, first, k int, matches []T) {
		weak := l.tag != "" && !strings.Contains(strings.ToLower(term), l.tag)
		var restrictTo map[string]bool
		total, err := l.count(ctx, &term)
		require.NoError(t, err)
		if weak {
			restrictTo = own
			first = 100
			require.GreaterOrEqual(t, total, int64(len(matches)))
		} else {
			require.Equal(t, int64(len(matches)), total, "search %q", term)
			zero, err := l.page(ctx, nil, 0, &term)
			require.NoError(t, err)
			require.NotNil(t, zero)
			require.Empty(t, zero)
			again, err := l.count(ctx, &term)
			require.NoError(t, err)
			require.Equal(t, total, again)
		}

		l.walk(t, ctx, term, first, 0, matches, restrictTo)
		l.walk(t, ctx, term, first, k, matches, restrictTo)
	}

	// Always split ties and exercise each escape, regardless of the random seed.
	for _, suffix := range []string{"", "%a", "_b", "\\a", "xa"} {
		term := l.tag + suffix
		matches := l.matches(term)
		check(t, term, 1, min(1, len(matches)), matches)
	}
	n := len(l.rows)
	sizes := rapid.SampledFrom([]int{1, 2, 3, 4, 5, 6, 7, n, n + 1, 100})
	rapid.Check(t, func(t *rapid.T) {
		term := drawWalkTerm(t, l.tag, columns)
		matches := l.matches(term)
		first := sizes.Draw(t, "first")
		k := rapid.IntRange(0, len(matches)).Draw(t, "start")
		check(t, term, first, k, matches)
	})
}

func (l listWalk[T, C]) walk(t require.TestingT, ctx context.Context, term string, first, start int, matches []T, own map[string]bool) {
	weak := own != nil
	var after *C
	if start > 0 {
		after = l.cursor(matches[start-1])
	}
	next := start
	// Shared tables can grow during a walk. Bound retries even if a cursor never advances.
	for range 256 {
		page, err := l.page(ctx, after, first, &term)
		require.NoError(t, err)
		require.LessOrEqual(t, len(page), first)
		if !weak {
			require.Len(t, page, min(first, len(matches)-next), "search %q after %d", term, next)
		}
		if len(page) == first {
			cursor := l.cursor(page[first-1])
			if weak && cursor == nil {
				continue
			}
			after = cursor
		}
		for _, row := range page {
			id := l.id(row)
			if weak && !own[id] {
				continue
			}
			require.Less(t, next, len(matches), "unexpected %s for %q", id, term)
			require.Equal(t, l.id(matches[next]), id, "search %q row %d", term, next)
			next++
		}
		if len(page) < first {
			require.Equal(t, len(matches), next, "search %q from %d", term, start)
			return
		}
	}
	require.FailNowf(t, "walk did not finish", "search %q from %d", term, start)
}

func drawWalkTerm(t *rapid.T, tag string, columns []string) string {
	tagged := tag != "" && rapid.IntRange(0, 3).Draw(t, "scope") != 0
	var term string
	switch rapid.IntRange(0, 5).Draw(t, "shape") {
	case 0:
		if tagged {
			return tag
		}
		return rapid.SampledFrom([]string{"", "  \t "}).Draw(t, "blank")
	case 1, 2:
		if tagged {
			term = tag
		}
		term += rapid.StringOfN(rapid.SampledFrom([]rune("ab%_\\")), 1, 3, 3).Draw(t, "short")
	default:
		s := rapid.SampledFrom(columns).Draw(t, "column")
		if tagged {
			at := strings.Index(s, tag)
			lo := rapid.IntRange(0, at).Draw(t, "left")
			hi := rapid.IntRange(at+len(tag), len(s)).Draw(t, "right")
			term = s[lo:hi]
		} else {
			lo := rapid.IntRange(0, len(s)-1).Draw(t, "left")
			term = s[lo:rapid.IntRange(lo+1, len(s)).Draw(t, "right")]
		}
	}
	b := []byte(term)
	for i, c := range b {
		if (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') && rapid.Bool().Draw(t, "flip") {
			b[i] ^= 'a' ^ 'A'
		}
	}
	term = string(b)
	if rapid.Bool().Draw(t, "pad") {
		term = " \t" + term + "  "
	}
	return term
}

func walkNames(tag string) []string {
	names := []string{"%aRed", "xaRed", "xbBlue", "_bBlue", "\\aSky", "aSky", "%aSky", "_bRed", "AbRed", "BaBlue", "AbSky", "BaRed"}
	for i, s := range names {
		names[i] = "Mix-" + tag + s
	}
	return names
}

func walkIDs(n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = uuid.NewString()
	}
	slices.Sort(ids)
	return ids
}

func walkFaces(names []string, i int) (string, string) {
	front, back := names[i], "Side-"+strconv.Itoa(i)
	if i%2 == 0 {
		front, back = back, front
	}
	return front, back
}

func compareCardBatchOrder(a, b *domain.Card) int {
	return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(a.Position, b.Position), cmp.Compare(a.ID, b.ID))
}

func checkCardWalk(t *testing.T) {
	ctx := t.Context()
	repo := repository.NewCardRepository(testDB.GORM)
	owner := insertAuthUser(t, ctx)
	deck := insertCardgroup(t, ctx, owner)
	other := newCardgroup(owner, "Other deck")
	seedCardgroup(t, ctx, other)
	names := walkNames("")
	ids := walkIDs(len(names))
	now := time.Now().UTC().Truncate(time.Microsecond)
	var rows []*domain.Card
	for i := range slices.Backward(ids) {
		front, back := walkFaces(names, i)
		c := newCard(deck.ID, front, back)
		c.ID = domain.CardID(ids[i])
		c.CreatedAt = now.Add(time.Duration(i/3) * time.Second)
		c.Position = []int{1, 1, 2, 3, 2, 1, 2, 1, 1, 3, 1, 2}[i]
		require.NoError(t, repo.Create(ctx, c))
		rows = append(rows, c)
		require.NoError(t, repo.Create(ctx, newCard(other.ID, front, back)))
	}
	listWalk[*domain.Card, repository.CardCursor]{
		rows: rows, compare: compareCardBatchOrder, cursor: cardCursorOf,
		id:      func(c *domain.Card) string { return string(c.ID) },
		columns: func(c *domain.Card) []string { return []string{string(c.Front), string(c.Back)} },
		page: func(ctx context.Context, a *repository.CardCursor, n int, s *string) ([]*domain.Card, error) {
			return repo.FindPageByCardgroup(ctx, deck.ID, a, n, s)
		},
		count: func(ctx context.Context, s *string) (int64, error) {
			return repo.CountByCardgroup(ctx, deck.ID, s)
		},
	}.check(t)
}

func compareDeckOrder(a, b *domain.Cardgroup) int {
	return cmp.Or(b.UpdatedAt.Compare(a.UpdatedAt), cmp.Compare(b.ID, a.ID))
}

func checkDeckWalk(t *testing.T) {
	ctx := t.Context()
	repo := repository.NewCardgroupRepository(testDB.GORM)
	owner := insertAuthUser(t, ctx)
	names := walkNames("")
	insertNamedCardgroups(t, ctx, insertAuthUser(t, ctx), names)
	ids := walkIDs(len(names))
	var rows []*domain.Cardgroup
	for batch := range 4 {
		// The trigger uses the transaction timestamp for updated_at.
		require.NoError(t, repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
			for _, offset := range []int{1, 0, 2} {
				i := batch + 4*offset
				d := newCardgroup(owner, names[i])
				d.ID = domain.CardgroupID(ids[i])
				if err := repo.CreateTx(ctx, tx, d); err != nil {
					return err
				}
				rows = append(rows, d)
			}
			return nil
		}))
	}
	listWalk[*domain.Cardgroup, repository.CardgroupCursor]{
		rows: rows, compare: compareDeckOrder,
		id:      func(d *domain.Cardgroup) string { return string(d.ID) },
		columns: func(d *domain.Cardgroup) []string { return []string{string(d.Name)} },
		cursor: func(d *domain.Cardgroup) *repository.CardgroupCursor {
			return &repository.CardgroupCursor{ID: string(d.ID), UpdatedAt: &d.UpdatedAt}
		},
		page: func(ctx context.Context, a *repository.CardgroupCursor, n int, s *string) ([]*domain.Cardgroup, error) {
			return repo.FindPageByOwner(ctx, domain.UserID(owner), a, n, s)
		},
		count: func(ctx context.Context, s *string) (int64, error) {
			return repo.CountByOwnerMatching(ctx, domain.UserID(owner), s)
		},
	}.check(t)
}

func compareMasterCardOrder(a, b *domain.MasterCard) int {
	return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.ID, b.ID))
}

func checkMasterCardWalk(t *testing.T) {
	ctx := t.Context()
	repo := repository.NewMasterCardRepository(testDB.GORM)
	deck := insertDraftMCG(t, ctx, "main-"+uuidShort())
	other := insertDraftMCG(t, ctx, "other-"+uuidShort())
	names := walkNames("")
	ids := walkIDs(len(names))
	var rows []*domain.MasterCard
	for i := range slices.Backward(ids) {
		front, back := walkFaces(names, i)
		c := newMasterCard(string(deck.ID), front, back, i%4)
		c.ID = domain.MasterCardID(ids[i])
		createMasterCardForTest(t, ctx, repo, c)
		rows = append(rows, c)
		createMasterCardForTest(t, ctx, repo, newMasterCard(string(other.ID), front, back, c.Position))
	}
	listWalk[*domain.MasterCard, repository.MasterCardCursor]{
		rows: rows, compare: compareMasterCardOrder,
		id:      func(c *domain.MasterCard) string { return string(c.ID) },
		columns: func(c *domain.MasterCard) []string { return []string{string(c.Front), string(c.Back)} },
		cursor: func(c *domain.MasterCard) *repository.MasterCardCursor {
			return &repository.MasterCardCursor{ID: string(c.ID), Position: &c.Position}
		},
		page: func(ctx context.Context, a *repository.MasterCardCursor, n int, s *string) ([]*domain.MasterCard, error) {
			return repo.FindPageByMasterCardgroup(ctx, deck.ID, a, n, s)
		},
		count: func(ctx context.Context, s *string) (int64, error) {
			return repo.CountByMasterCardgroup(ctx, deck.ID, s)
		},
	}.check(t)
}

func compareCatalogOrder(a, b *repository.MasterCatalogItem) int {
	return cmp.Or(cmp.Compare(a.Cardgroup.SortOrder, b.Cardgroup.SortOrder), cmp.Compare(a.Cardgroup.ID, b.Cardgroup.ID))
}

func checkCatalogWalk(t *testing.T, published bool) {
	ctx := t.Context()
	repo := repository.NewMasterCardgroupRepository(testDB.GORM)
	tag := uuidShort()
	names := walkNames(tag)
	ids := walkIDs(len(names))
	page, count := repo.FindPageAnyStatus, repo.CountAnyStatus
	if published {
		page, count = repo.FindPublishedPage, repo.CountPublished
		all := strings.Join(names, "-")
		draft := insertDraftMCG(t, ctx, "draft-"+all)
		insertMasterCards(t, ctx, string(draft.ID), 1)
		insertPublishedMCG(t, ctx, "empty-"+all, 0)
	}
	var rows []*repository.MasterCatalogItem
	for i := range slices.Backward(ids) {
		d := newMasterCardgroupMinimal(names[i])
		d.ID = domain.MasterCardgroupID(ids[i])
		d.SortOrder = i % 4
		if published || i%3 != 0 {
			d.Status = domain.MasterStatusPublished
		}
		createMasterCardgroupForTest(t, ctx, repo, d)
		if published || i%3 != 1 {
			insertMasterCards(t, ctx, string(d.ID), 1)
		}
		rows = append(rows, &repository.MasterCatalogItem{Cardgroup: d})
	}
	listWalk[*repository.MasterCatalogItem, repository.MasterCatalogCursor]{
		rows: rows, tag: tag, compare: compareCatalogOrder, page: page, count: count,
		id:      func(c *repository.MasterCatalogItem) string { return string(c.Cardgroup.ID) },
		columns: func(c *repository.MasterCatalogItem) []string { return []string{string(c.Cardgroup.Name)} },
		cursor: func(c *repository.MasterCatalogItem) *repository.MasterCatalogCursor {
			return &repository.MasterCatalogCursor{ID: string(c.Cardgroup.ID), SortOrder: &c.Cardgroup.SortOrder}
		},
	}.check(t)
}

func checkUserWalk(t *testing.T) {
	ctx := t.Context()
	repo := repository.NewUserRepository(testDB.GORM)
	tag := uuidShort()
	names := walkNames(tag)
	ids := walkIDs(len(names))
	now := time.Now().UTC().Truncate(time.Microsecond)
	created := make(map[domain.UserID]time.Time)
	cursors := make(map[domain.UserID]*repository.UserCursor)
	var rows []*domain.User
	for i := range slices.Backward(ids) {
		stamp := now.Add(time.Duration(i%4) * time.Second)
		id := insertUserWithName(t, ctx, names[i], stamp, ids[i])
		cursor, err := repo.FindCursor(ctx, domain.UserID(id))
		require.NoError(t, err)
		name := domain.DisplayName(names[i])
		u := &domain.User{ID: domain.UserID(id), DisplayName: &name}
		created[u.ID] = stamp
		cursors[u.ID] = cursor
		rows = append(rows, u)
	}
	listWalk[*domain.User, repository.UserCursor]{
		rows: rows, tag: tag, page: repo.ListPage, count: repo.CountMatching,
		id:      func(u *domain.User) string { return string(u.ID) },
		columns: func(u *domain.User) []string { return []string{string(*u.DisplayName)} },
		compare: func(a, b *domain.User) int {
			return cmp.Or(created[b.ID].Compare(created[a.ID]), cmp.Compare(a.ID, b.ID))
		},
		cursor: func(u *domain.User) *repository.UserCursor {
			if c := cursors[u.ID]; c != nil {
				return c
			}
			// Another test can delete a page boundary before we hydrate it. Retry that page.
			c, err := repo.FindCursor(ctx, u.ID)
			if errors.Is(err, repository.ErrNotFound) {
				return nil
			}
			require.NoError(t, err)
			return c
		},
	}.check(t)
}
