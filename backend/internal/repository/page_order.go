package repository

// PageSortKey names what a connection is ordered by. The zero value is invalid.
type PageSortKey uint8

const (
	SortByID PageSortKey = iota + 1
	SortByUpdatedAt
	SortByPosition
	SortBySortOrder
)

// PageOrder is a connection's fixed ordering. The id column always breaks ties.
type PageOrder struct {
	Key       PageSortKey
	Direction SortOrder
}

var (
	CardPageOrder          = PageOrder{Key: SortByID, Direction: SortAsc}
	CardgroupPageOrder     = PageOrder{Key: SortByUpdatedAt, Direction: SortDesc}
	MasterCardPageOrder    = PageOrder{Key: SortByPosition, Direction: SortAsc}
	MasterCatalogPageOrder = PageOrder{Key: SortBySortOrder, Direction: SortAsc}
)

// column maps the key to its SQL column. It panics on an unknown key.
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
	default:
		panic("unknown page sort key")
	}
}
