package repository_test

import (
	"testing"

	"github.com/rotisserie/eris"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"backend/internal/database"
	"backend/internal/domain"
	"backend/internal/repository"
)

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
	page, err := repo.FindPageByOwner(ctx, domain.UserID(owner), nil, 0, &search)
	require.NoError(t, err)
	require.Zero(t, counts)
	total, err := repo.CountByOwnerMatching(ctx, domain.UserID(owner), &search)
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
				_, err = repo.CountByOwnerMatching(t.Context(), domain.UserID(owner), nil)
			} else {
				_, err = repo.FindPageByOwner(t.Context(), domain.UserID(owner), tc.after, 1, nil)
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

	page, err := repo.FindPageByCardgroup(ctx, parent.ID, nil, 1000, nil)
	require.NoError(t, err)
	total, err := repo.CountByCardgroup(ctx, parent.ID, nil)
	require.NoError(t, err)
	require.Equal(t, int64(102), total)
	require.Len(t, page, 101)
}
