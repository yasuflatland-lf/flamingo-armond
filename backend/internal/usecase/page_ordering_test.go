package usecase

import (
	"testing"

	"backend/internal/cursor"
	"backend/internal/repository"

	"github.com/stretchr/testify/require"
)

func TestCursorOrdering_TokensAreFrozen(t *testing.T) {
	t.Parallel()
	require.Equal(t, PageOrdering{OrderBy: "id", Direction: "ASC"}, cardOrdering)
	require.Equal(t, PageOrdering{OrderBy: "updated_at", Direction: "DESC"}, cardgroupOrdering)
	require.Equal(t, PageOrdering{OrderBy: "position", Direction: "ASC"}, masterCardOrdering)
	require.Equal(t, PageOrdering{OrderBy: "sort_order", Direction: "ASC"}, masterCatalogOrdering)
}

func TestCursorOrdering_PreviouslyIssuedCursorsStillMatch(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		ordering PageOrdering
		encoded  string
	}{
		{cardOrdering, "v2:eyJpIjoiYWJjIiwibyI6ImlkIiwiZCI6IkFTQyIsImsiOiIifQ"},
		{cardgroupOrdering, "v2:eyJpIjoiYWJjIiwibyI6InVwZGF0ZWRfYXQiLCJkIjoiREVTQyIsImsiOiIyMDI2LTAxLTAxVDAwOjAwOjAwWiJ9"},
		{masterCardOrdering, "v2:eyJpIjoiYWJjIiwibyI6InBvc2l0aW9uIiwiZCI6IkFTQyIsImsiOiIzIn0"},
		{masterCatalogOrdering, "v2:eyJpIjoiYWJjIiwibyI6InNvcnRfb3JkZXIiLCJkIjoiQVNDIiwiayI6IjcifQ"},
	} {
		p, err := cursor.Decode(tc.encoded)
		require.NoError(t, err)
		require.True(t, p.HasOrdering)
		require.NoError(t, requireCursorOrdering(p, tc.ordering, "after"))
	}
}

func TestCursorOrderingOf_UnknownKeyPanics(t *testing.T) {
	t.Parallel()
	for _, key := range []repository.PageSortKey{0, 255} {
		require.Panics(t, func() {
			cursorOrderingOf(repository.PageOrder{Key: key, Direction: repository.SortAsc})
		})
	}
}
