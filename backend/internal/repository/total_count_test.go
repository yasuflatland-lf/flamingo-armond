package repository_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
)

func checkCountWalk[T, C any](t *testing.T, search string, first, want int,
	count func(context.Context, *string) (int64, error),
	page func(context.Context, *C, int, *string) ([]*T, error),
	cursor func(*T) *C,
) {
	t.Helper()
	ctx := t.Context()
	total, err := count(ctx, &search)
	require.NoError(t, err)
	var after *C
	walked := 0
	for {
		rows, err := page(ctx, after, first, &search)
		require.NoError(t, err)
		if len(rows) == 0 {
			break
		}
		walked += len(rows)
		require.LessOrEqual(t, walked, want, "search %q", search)
		after = cursor(rows[len(rows)-1])
	}
	require.Equal(t, want, walked, "search %q", search)
	require.Equal(t, int64(walked), total, "search %q", search)
}

func TestConnectionCounts_Property_MatchFullWalk(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	cards := repository.NewCardRepository(testDB.GORM)
	decks := repository.NewCardgroupRepository(testDB.GORM)
	masters := repository.NewMasterCardRepository(testDB.GORM)
	catalog := repository.NewMasterCardgroupRepository(testDB.GORM)
	users := repository.NewUserRepository(testDB.GORM)
	rng := rand.New(rand.NewPCG(42, 91))
	owner := insertAuthUser(t, ctx)
	deck := insertCardgroup(t, ctx, owner)
	tag := uuidShort()
	master := insertDraftMCG(t, ctx, "parent-"+uuidShort())

	// The xa and xb suffixes expose unescaped % and _ wildcards.
	suffixes := []string{"%a", "_b", "xa", "xb", "%a", "_b", "%a", "_b"}
	for range 8 {
		suffixes = append(suffixes, []string{"%a", "_b", "xa", "xb", "plain"}[rng.IntN(5)])
	}
	names := make([]string, len(suffixes))
	visible := make([]bool, len(names))
	for i, suffix := range suffixes {
		name := fmt.Sprintf("%s%s-%d", tag, suffix, i)
		names[i] = name
		insertUserWithName(t, ctx, name, time.Now().Add(-time.Duration(i)*time.Minute))
		front, back := name, fmt.Sprintf("other-%d", i)
		if rng.IntN(2) == 0 {
			front, back = back, front
		}
		require.NoError(t, cards.Create(ctx, newCard(deck.ID, front, back)))
		createMasterCardForTest(t, ctx, masters, newMasterCard(master.ID, front, back, i+1))
		switch {
		case i == 4 || i == 5:
			insertDraftMCG(t, ctx, name)
		case i == 6 || i == 7:
			insertPublishedMCG(t, ctx, name, i)
		default:
			insertCatalogVisibleMCG(t, ctx, name, rng.IntN(4))
			visible[i] = true
		}
	}
	insertNamedCardgroups(t, ctx, owner, names)
	other := insertNamedCardgroups(t, ctx, insertAuthUser(t, ctx), names[:1])[0]
	require.NoError(t, cards.Create(ctx, newCard(other.ID, names[0], "other")))
	otherMaster := insertDraftMCG(t, ctx, "other-"+uuidShort())
	createMasterCardForTest(t, ctx, masters, newMasterCard(otherMaster.ID, names[0], "other", 1))

	terms := []string{tag, tag + "%", tag + "_", tag + "%b", tag + "_a"}
	for range 5 {
		name := names[rng.IntN(len(names))]
		terms = append(terms, name[:len(tag)+1+rng.IntN(len(name)-len(tag))])
	}
	for i, term := range terms {
		t.Run(fmt.Sprintf("%d-%s", i, term), func(t *testing.T) {
			want, published := 0, 0
			for j, name := range names {
				if strings.Contains(name, term) {
					want++
					if visible[j] {
						published++
					}
				}
			}
			first := 1 + rng.IntN(3)
			checkCountWalk(t, term, first, want,
				func(ctx context.Context, s *string) (int64, error) {
					return cards.CountByCardgroup(ctx, string(deck.ID), s)
				},
				func(ctx context.Context, a *repository.CardCursor, n int, s *string) ([]*domain.Card, error) {
					return cards.FindPageByCardgroup(ctx, string(deck.ID), a, n, s)
				},
				cardCursorOf)
			checkCountWalk(t, term, first, want,
				func(ctx context.Context, s *string) (int64, error) { return decks.CountByOwnerMatching(ctx, owner, s) },
				func(ctx context.Context, a *repository.CardgroupCursor, n int, s *string) ([]*domain.Cardgroup, error) {
					return decks.FindPageByOwner(ctx, owner, a, n, s)
				},
				func(c *domain.Cardgroup) *repository.CardgroupCursor {
					return &repository.CardgroupCursor{ID: string(c.ID), UpdatedAt: &c.UpdatedAt}
				})
			checkCountWalk(t, term, first, want,
				func(ctx context.Context, s *string) (int64, error) {
					return masters.CountByMasterCardgroup(ctx, master.ID, s)
				},
				func(ctx context.Context, a *repository.MasterCardCursor, n int, s *string) ([]*domain.MasterCard, error) {
					return masters.FindPageByMasterCardgroup(ctx, master.ID, a, n, s)
				},
				func(c *domain.MasterCard) *repository.MasterCardCursor {
					return &repository.MasterCardCursor{ID: c.ID, Position: &c.Position}
				})
			catalogCursor := func(item *repository.MasterCatalogItem) *repository.MasterCatalogCursor {
				return &repository.MasterCatalogCursor{ID: item.Cardgroup.ID, SortOrder: &item.Cardgroup.SortOrder}
			}
			checkCountWalk(t, term, first, published, catalog.CountPublished, catalog.FindPublishedPage, catalogCursor)
			checkCountWalk(t, term, first, want, catalog.CountAnyStatus, catalog.FindPageAnyStatus, catalogCursor)
			checkCountWalk(t, term, first, want, users.CountMatching, users.ListPage, func(u *domain.User) *repository.UserCursor {
				cursor, err := users.FindCursor(ctx, string(u.ID))
				require.NoError(t, err)
				return cursor
			})
		})
	}
}
