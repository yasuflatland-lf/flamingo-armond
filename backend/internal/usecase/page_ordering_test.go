package usecase

import (
	"testing"

	"backend/internal/repository"

	"github.com/stretchr/testify/require"
)

func TestCursorOrdering_TokensAreFrozen(t *testing.T) {
	t.Parallel()
	require.Equal(t, PageOrdering{OrderBy: "created_at,position", Direction: "DESC,ASC,ASC"}, cardOrdering)
	require.Equal(t, PageOrdering{OrderBy: "updated_at", Direction: "DESC"}, cardgroupOrdering)
	require.Equal(t, PageOrdering{OrderBy: "position", Direction: "ASC"}, masterCardOrdering)
	require.Equal(t, PageOrdering{OrderBy: "sort_order", Direction: "ASC"}, masterCatalogOrdering)
}

func TestCursorOrderingOf_UnknownKeyPanics(t *testing.T) {
	t.Parallel()
	for _, key := range []repository.PageSortKey{0, 255} {
		require.Panics(t, func() {
			cursorOrderingOf(repository.PageOrder{Key: key, Direction: repository.SortAsc})
		})
	}
}
