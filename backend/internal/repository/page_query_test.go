package repository_test

import (
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/rotisserie/eris"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"backend/internal/database"
	"backend/internal/domain"
	"backend/internal/repository"
)

func TestPageQuery_Property_WalkReturnsEveryRowOnce(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	rng := rand.New(rand.NewPCG(1670, 1))
	cards := repository.NewCardRepository(testDB.GORM)
	groups := repository.NewCardgroupRepository(testDB.GORM)
	users := repository.NewUserRepository(testDB.GORM)
	for trial := range 12 {
		n, first := rng.IntN(21), 1+rng.IntN(6)
		t.Run(fmt.Sprintf("trial-%d/rows-%d/first-%d", trial, n, first), func(t *testing.T) {
			owner := insertAuthUser(t, ctx)
			parent := insertCardgroup(t, ctx, owner)
			wantCards := sortByBatchOrder(insertCards(t, ctx, cards, parent.ID, n))
			var cardAfter *repository.CardCursor
			for offset := 0; ; offset += first {
				page, err := cards.FindPageByCardgroup(ctx, string(parent.ID), cardAfter, first, nil)
				require.NoError(t, err)
				total, err := cards.CountByCardgroup(ctx, string(parent.ID), nil)
				require.NoError(t, err)
				require.Equal(t, int64(n), total)
				require.NotNil(t, page)
				require.Len(t, page, min(first, max(0, n-offset)))
				if len(page) == 0 {
					break
				}
				for i, card := range page {
					require.Equal(t, wantCards[offset+i].ID, card.ID)
				}
				cardAfter = cardCursorOf(page[len(page)-1])
			}

			search := "walk-deck"
			decks := make([]*domain.Cardgroup, n)
			// The trigger assigns the same updated_at to every insert in a transaction.
			for start := 0; start < n; {
				end := min(n, start+1+rng.IntN(5))
				require.NoError(t, testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
					for i := start; i < end; i++ {
						decks[i] = newCardgroup(owner, fmt.Sprintf("%s-%d", search, i))
						if err := groups.CreateTx(ctx, repository.NewTxForTest(tx), decks[i]); err != nil {
							return err
						}
					}
					return nil
				}))
				start = end
			}
			wantDecks := sortCardgroupsByUpdatedAt(decks)
			var deckAfter *repository.CardgroupCursor
			for offset := 0; ; offset += first {
				page, err := groups.FindPageByOwner(ctx, owner, deckAfter, first, &search)
				require.NoError(t, err)
				total, err := groups.CountByOwnerMatching(ctx, owner, &search)
				require.NoError(t, err)
				require.Equal(t, int64(n), total)
				require.NotNil(t, page)
				require.Len(t, page, min(first, max(0, n-offset)))
				if len(page) == 0 {
					break
				}
				for i, deck := range page {
					require.Equal(t, wantDecks[offset+i].ID, deck.ID)
				}
				last := page[len(page)-1]
				deckAfter = &repository.CardgroupCursor{ID: string(last.ID), UpdatedAt: &last.UpdatedAt}
			}

			userSearch := "walk-user-" + owner
			ids := make([]string, n)
			now := time.Now().UTC().Truncate(time.Microsecond)
			for i := range ids {
				ids[i] = insertUserWithName(t, ctx, userSearch, now.Add(time.Duration(i/3)*time.Second))
			}
			wantUsers := expectedListOrder(t, ctx, ids)
			var userAfter *repository.UserCursor
			for offset := 0; ; offset += first {
				page, err := users.ListPage(ctx, userAfter, first, &userSearch)
				require.NoError(t, err)
				total, err := users.CountMatching(ctx, &userSearch)
				require.NoError(t, err)
				require.Equal(t, int64(n), total)
				require.NotNil(t, page)
				require.Len(t, page, min(first, max(0, n-offset)))
				if len(page) == 0 {
					break
				}
				for i, user := range page {
					require.Equal(t, wantUsers[offset+i], string(user.ID))
				}
				userAfter, err = users.FindCursor(ctx, string(page[len(page)-1].ID))
				require.NoError(t, err)
			}
		})
	}
}

func pageQueryDB(t *testing.T, callback func(*gorm.DB)) *gorm.DB {
	t.Helper()
	db, err := database.Open(t.Context(), database.Config{URL: testDSN, MaxConns: 1})
	require.NoError(t, err)
	t.Cleanup(db.Close)
	require.NoError(t, db.GORM.Callback().Query().Before("gorm:query").Register("test:page_query", callback))
	return db.GORM
}

func TestPageQuery_ZeroFirst_CountsWithoutReadingRows(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	owner := insertAuthUser(t, ctx)
	search := "count-only"
	insertNamedCardgroups(t, ctx, owner, []string{"count-only-a", "count-only-b", "other"})
	var counts, reads int
	db := pageQueryDB(t, func(tx *gorm.DB) {
		if _, ok := tx.Statement.Dest.(*int64); ok {
			counts++
		} else {
			reads++
		}
	})
	repo := repository.NewCardgroupRepository(db)
	page, err := repo.FindPageByOwner(ctx, owner, nil, 0, &search)
	require.NoError(t, err)
	require.Zero(t, counts)
	total, err := repo.CountByOwnerMatching(ctx, owner, &search)
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.NotNil(t, page)
	require.Empty(t, page)
	require.Equal(t, 1, counts)
	require.Zero(t, reads)
}

func TestPageQuery_WrapMessages(t *testing.T) {
	t.Parallel()
	owner := insertAuthUser(t, t.Context())
	for _, tc := range []struct {
		stage string
		after *repository.CardgroupCursor
		want  string
	}{
		{"count", nil, "repository: cardgroup: count by owner: injected failure"},
		{"cursor", &repository.CardgroupCursor{ID: owner}, "repository: cardgroup: build cursor where: repository: cardgroup: cursor missing updated_at column"},
		{"find", nil, "repository: cardgroup: find page by owner: injected failure"},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			t.Parallel()
			db := pageQueryDB(t, func(tx *gorm.DB) {
				_, count := tx.Statement.Dest.(*int64)
				if (count && tc.stage == "count") || (!count && tc.stage == "find") {
					tx.AddError(eris.New("injected failure"))
				}
			})
			repo := repository.NewCardgroupRepository(db)
			var err error
			if tc.stage == "count" {
				_, err = repo.CountByOwnerMatching(t.Context(), owner, nil)
			} else {
				_, err = repo.FindPageByOwner(t.Context(), owner, tc.after, 1, nil)
			}
			require.EqualError(t, err, tc.want)
		})
	}
}

func TestPageQuery_ClampsFirst(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	owner := insertAuthUser(t, ctx)
	parent := insertCardgroup(t, ctx, owner)
	repo := repository.NewCardRepository(testDB.GORM)
	insertCards(t, ctx, repo, parent.ID, 102)

	page, err := repo.FindPageByCardgroup(ctx, string(parent.ID), nil, 1000, nil)
	require.NoError(t, err)
	total, err := repo.CountByCardgroup(ctx, string(parent.ID), nil)
	require.NoError(t, err)
	require.Equal(t, int64(102), total)
	require.Len(t, page, 101)
}
