package repository

type PageSortKey uint8

const (
	SortByID PageSortKey = iota + 1
	SortByUpdatedAt
	SortByPosition
	SortBySortOrder
	SortByCreatedAt
)

type PageOrder struct {
	Key          PageSortKey
	Direction    SortOrder
	TieKey       PageSortKey // zero: no second key
	TieDirection SortOrder
	IDDirection  SortOrder // empty: same as Direction
}

var (
	CardBatchOrder = PageOrder{
		Key: SortByCreatedAt, Direction: SortDesc,
		TieKey: SortByPosition, TieDirection: SortAsc,
		IDDirection: SortAsc,
	}
	CardgroupPageOrder     = PageOrder{Key: SortByUpdatedAt, Direction: SortDesc}
	MasterCardPageOrder    = PageOrder{Key: SortByPosition, Direction: SortAsc}
	MasterCatalogPageOrder = PageOrder{Key: SortBySortOrder, Direction: SortAsc}
	// The ID breaks timestamp ties so pagination stays deterministic.
	UserPageOrder = PageOrder{Key: SortByCreatedAt, Direction: SortDesc, IDDirection: SortAsc}
)

func (k PageSortKey) column() string {
	switch k {
	case SortByID:
		return "id"
	case SortByUpdatedAt:
		return "updated_at"
	case SortByPosition:
		return "position"
	case SortBySortOrder:
		return "sort_order"
	case SortByCreatedAt:
		return "created_at"
	default:
		panic("unknown page sort key")
	}
}
