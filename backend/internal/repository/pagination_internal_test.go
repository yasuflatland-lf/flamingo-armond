package repository

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func ptrTime(t time.Time) *time.Time { return &t }
func ptrInt(i int) *int              { return &i }

func TestCursorSpec_IDDirection(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	cases := []struct {
		name      string
		dir       SortOrder
		userSpec  bool
		wantOrder string
		wantWhere string
	}{
		{"default ASC", SortAsc, false, "created_at ASC, id ASC", "(created_at > ? OR (created_at = ? AND id > ?))"},
		{"default DESC", SortDesc, false, "created_at DESC, id DESC", "(created_at < ? OR (created_at = ? AND id < ?))"},
		{"user spec id ASC override", UserPageOrder.Direction, true, "created_at DESC, id ASC", "(created_at < ? OR (created_at = ? AND id > ?))"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			spec := cursorSpec{
				orderCol:   "created_at",
				fieldValue: func() (any, error) { return now, nil },
			}
			if c.userSpec {
				spec = userCursorSpec(&UserCursor{ID: "uid", CreatedAt: now})
			}
			require.Equal(t, c.wantOrder, buildOrderClause(spec, c.dir))
			clause, args, err := buildCursorWhere(spec, c.dir, "uid")
			require.NoError(t, err)
			require.Equal(t, c.wantWhere, clause)
			require.Equal(t, []any{now, now, "uid"}, args)
		})
	}
}

func TestCursorSpec_TieKey(t *testing.T) {
	t.Parallel()
	cur := &CardCursor{ID: "cid", CreatedAt: time.Now().UTC(), Position: 4}
	for _, tc := range []struct{ alias, order, where string }{
		{"cards", "cards.created_at DESC, cards.position ASC, cards.id ASC", "(cards.created_at <= ? AND (cards.created_at < ? OR cards.position > ? OR (cards.position = ? AND cards.id > ?)))"},
		{"", "created_at DESC, position ASC, id ASC", "(created_at <= ? AND (created_at < ? OR position > ? OR (position = ? AND id > ?)))"},
	} {
		spec := cardCursorSpec(tc.alias, cur)
		require.Equal(t, tc.order, buildOrderClause(spec, CardBatchOrder.Direction))
		clause, args, err := buildCursorWhere(spec, CardBatchOrder.Direction, cur.ID)
		require.NoError(t, err)
		require.Equal(t, tc.where, clause)
		require.Equal(t, []any{cur.CreatedAt, cur.CreatedAt, 4, 4, cur.ID}, args)
	}
	reverse := cardCursorSpec("", cur)
	reverse.tieDir, reverse.idDir = SortDesc, SortDesc
	require.Equal(t, "created_at ASC, position DESC, id DESC", buildOrderClause(reverse, SortAsc))
	clause, _, err := buildCursorWhere(reverse, SortAsc, cur.ID)
	require.NoError(t, err)
	require.Equal(t, "(created_at >= ? AND (created_at > ? OR position < ? OR (position = ? AND id < ?)))", clause)

	empty := cardCursorSpec("", nil)
	_, err = empty.fieldValue()
	require.Error(t, err)
	_, err = empty.tieValue()
	require.Error(t, err)
}

func TestCardBatchOrderBy_MatchesCardListOrder(t *testing.T) {
	t.Parallel()
	require.Equal(t, "created_at DESC, position ASC, id ASC", cardBatchOrderBy(""))
	listOrder := buildOrderClause(cardCursorSpec("cards", nil), CardBatchOrder.Direction)
	require.Equal(t, listOrder, cardBatchOrderBy("cards"))
}

func TestOrderClause_Card(t *testing.T) {
	t.Parallel()
	require.Equal(t, "cards.created_at DESC, cards.position ASC, cards.id ASC", buildOrderClause(cardCursorSpec("cards", nil), CardBatchOrder.Direction))
}

func TestCursorWhere_Card(t *testing.T) {
	t.Parallel()
	cur := &CardCursor{ID: "cid", CreatedAt: time.Now().UTC(), Position: 4}
	clause, args, err := buildCursorWhere(cardCursorSpec("cards", cur), CardBatchOrder.Direction, cur.ID)
	require.NoError(t, err)
	require.Equal(t, "(cards.created_at <= ? AND (cards.created_at < ? OR cards.position > ? OR (cards.position = ? AND cards.id > ?)))", clause)
	require.Equal(t, []any{cur.CreatedAt, cur.CreatedAt, 4, 4, cur.ID}, args)
}

func TestOrderClause_Cardgroup(t *testing.T) {
	t.Parallel()
	require.Equal(t, "updated_at DESC, id DESC", buildOrderClause(cardgroupCursorSpec(nil), CardgroupPageOrder.Direction))
}

func TestCursorWhere_Cardgroup(t *testing.T) {
	t.Parallel()
	ua := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	cur := &CardgroupCursor{ID: "gid", UpdatedAt: ptrTime(ua)}

	clause, args, err := buildCursorWhere(cardgroupCursorSpec(cur), CardgroupPageOrder.Direction, cur.ID)
	require.NoError(t, err)
	require.Equal(t, "(updated_at < ? OR (updated_at = ? AND id < ?))", clause)
	require.Equal(t, []any{ua, ua, "gid"}, args)

	_, _, err = buildCursorWhere(cardgroupCursorSpec(&CardgroupCursor{}), CardgroupPageOrder.Direction, "gid")
	require.Error(t, err)
	require.Contains(t, err.Error(), "repository: cardgroup: cursor missing")
}

func TestOrderClause_MasterCard(t *testing.T) {
	t.Parallel()
	require.Equal(t, "master_cards.position ASC, master_cards.id ASC", buildOrderClause(masterCardCursorSpec(nil), MasterCardPageOrder.Direction))
}

func TestCursorWhere_MasterCard(t *testing.T) {
	t.Parallel()
	cur := &MasterCardCursor{ID: "mid", Position: ptrInt(7)}

	clause, args, err := buildCursorWhere(masterCardCursorSpec(cur), MasterCardPageOrder.Direction, cur.ID)
	require.NoError(t, err)
	require.Equal(t,
		"(master_cards.position > ? OR (master_cards.position = ? AND master_cards.id > ?))",
		clause)
	require.Equal(t, []any{7, 7, "mid"}, args)

	_, _, err = buildCursorWhere(masterCardCursorSpec(&MasterCardCursor{}), MasterCardPageOrder.Direction, "mid")
	require.Error(t, err)
	require.Contains(t, err.Error(), "repository: master card: cursor missing")
}

func TestOrderClause_MasterCatalog(t *testing.T) {
	t.Parallel()
	require.Equal(t, "mcg.sort_order ASC, mcg.id ASC", buildOrderClause(masterCatalogCursorSpec(nil), MasterCatalogPageOrder.Direction))
}

func TestCursorWhere_MasterCatalog(t *testing.T) {
	t.Parallel()
	cur := &MasterCatalogCursor{ID: "cgid", SortOrder: ptrInt(3)}

	clause, args, err := buildCursorWhere(masterCatalogCursorSpec(cur), MasterCatalogPageOrder.Direction, cur.ID)
	require.NoError(t, err)
	require.Equal(t,
		"(mcg.sort_order > ? OR (mcg.sort_order = ? AND mcg.id > ?))",
		clause)
	require.Equal(t, []any{3, 3, "cgid"}, args)

	_, _, err = buildCursorWhere(masterCatalogCursorSpec(&MasterCatalogCursor{}), MasterCatalogPageOrder.Direction, "cgid")
	require.Error(t, err)
	require.Contains(t, err.Error(), "repository: master cardgroup: cursor missing")
}

func TestPageSortKey_EveryKeyHasColumn(t *testing.T) {
	t.Parallel()
	seen := make(map[string]PageSortKey)
	for key := SortByID; key <= SortByCreatedAt; key++ {
		col := key.column()
		require.NotEmpty(t, col)
		require.NotContains(t, seen, col)
		seen[col] = key
	}
}
