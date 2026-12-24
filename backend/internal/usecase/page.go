package usecase

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

// The repository cap needs room for one extra row even at the maximum page size.
func resolveStandardPageSize(first *int) (int, error) {
	if first == nil {
		return defaultPageSize, nil
	}
	if *first < 0 {
		return 0, nil
	}
	if *first > maxPageSize {
		return maxPageSize, nil
	}
	return *first, nil
}

// The larger default simplifies single-page admin views.
func resolveAdminPageSize(first *int) (int, error) {
	if first == nil {
		return maxPageSize, nil
	}
	if *first < 0 {
		return 0, ucerr.NewValidationError("first", "first must be >= 0")
	}
	if *first > maxPageSize {
		return 0, ucerr.NewValidationError("first", fmt.Sprintf("first must be <= %d", maxPageSize))
	}
	return *first, nil
}

func TrimAndDetect[T any](items []T, want int) (out []T, hasMore bool) {
	if want > 0 && len(items) > want {
		return items[:want], true
	}
	return items, false
}

// Coupling validation to page sizing prevents callers from skipping it and gives argument errors precedence over cursor errors.
func resolveRelayPage(
	first *int,
	after *PageCursor,
	clamp func(first *int) (int, error),
) (int, error) {
	if err := validateRelayArgs(first, after); err != nil {
		return 0, err
	}
	return clamp(first)
}

// The extra row establishes only the next page, so the previous-page flag needs the decoded cursor.
func assemblePage[T any](
	first int,
	hasAfter bool,
	fetch func(want int) ([]T, error),
) (items []T, hasNext, hasPrev bool, err error) {
	want := first
	if want > 0 {
		want++
	}
	items, err = fetch(want)
	if err != nil {
		return nil, false, false, err
	}
	if first > 0 {
		items, hasNext = TrimAndDetect(items, first)
		hasPrev = hasAfter
	}
	return items, hasNext, hasPrev, nil
}

// PageCursor is a decoded page bookmark. The zero value means "supplied but empty".
type PageCursor struct {
	ID          string
	HasOrdering bool
	Ordering    PageOrdering
	OrderKey    string
	// Malformed marks a cursor the transport could not decode.
	Malformed bool
}

func requirePageCursor(c *PageCursor, field string) (cur PageCursor, present bool, err error) {
	if c == nil || *c == (PageCursor{}) {
		return PageCursor{}, false, nil
	}
	id, ok := domain.CanonicalID(c.ID)
	if c.Malformed || !ok {
		return PageCursor{}, false, ucerr.NewValidationError(field, "invalid cursor")
	}
	cur = *c
	cur.ID = id
	return cur, true, nil
}

// Cursor ordering tokens must remain stable across database column renames.
type PageOrdering struct {
	OrderBy   string
	Direction string
}

// Changing a token invalidates outstanding cursors for that ordering.
func cursorOrderingOf(o repository.PageOrder) PageOrdering {
	ord := PageOrdering{OrderBy: cursorSortToken(o.Key), Direction: string(o.Direction)}
	if o.TieKey != 0 {
		idDir := o.IDDirection
		if idDir == "" {
			idDir = o.Direction
		}
		ord.OrderBy += "," + cursorSortToken(o.TieKey)
		ord.Direction += "," + string(o.TieDirection) + "," + string(idDir)
	}
	return ord
}

func cursorSortToken(key repository.PageSortKey) string {
	switch key {
	case repository.SortByID:
		return "id"
	case repository.SortByUpdatedAt:
		return "updated_at"
	case repository.SortByPosition:
		return "position"
	case repository.SortBySortOrder:
		return "sort_order"
	case repository.SortByCreatedAt:
		return "created_at"
	default:
		panic("unknown page sort key")
	}
}

// Comparing a saved key against a different column or sort direction silently selects the wrong page.
func requireCursorOrdering(c PageCursor, ord PageOrdering, field string) error {
	if !c.HasOrdering {
		return nil
	}
	if c.Ordering != ord {
		return ucerr.NewValidationError(field, "cursor does not match the requested ordering")
	}
	return nil
}

type cursorHydration[T any, C any] struct {
	ordering  PageOrdering
	find      func(ctx context.Context, id string) (T, error)
	inScope   func(row T) bool
	newCursor func(id string) *C
	applyKey  func(c *C, key string) error
	fromRow   func(c *C, row T)
	infraWrap string
}

func resolveHydratedCursor[T any, C any](
	ctx context.Context,
	after *PageCursor,
	field string,
	h cursorHydration[T, C],
) (*C, error) {
	p, present, err := requirePageCursor(after, field)
	if err != nil {
		return nil, err
	}
	if !present {
		return nil, nil
	}
	if err := requireCursorOrdering(p, h.ordering, field); err != nil {
		return nil, err
	}
	row, err := h.find(ctx, p.ID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ucerr.NewValidationError(field, "cursor not found")
		}
		return nil, wrapInfraErr(err, h.infraWrap)
	}
	if h.inScope != nil && !h.inScope(row) {
		return nil, ucerr.NewValidationError(field, "cursor not found")
	}

	c := h.newCursor(p.ID)
	if p.HasOrdering {
		if err := h.applyKey(c, p.OrderKey); err != nil {
			return nil, ucerr.NewValidationError(field, "invalid cursor")
		}
		return c, nil
	}
	h.fromRow(c, row)
	return c, nil
}

func orderKeysOf[T any](rows []T, keyed func(T) (id, key string, ok bool)) map[string]string {
	keys := make(map[string]string, len(rows))
	for _, row := range rows {
		if id, key, ok := keyed(row); ok {
			keys[id] = key
		}
	}
	return keys
}

// Paging by ID would silently ignore the supplied ordering.
func rejectOrderedCursor(c PageCursor, field string) error {
	if c.HasOrdering {
		return ucerr.NewValidationError(field, "cursor does not match the requested ordering")
	}
	return nil
}

var errCursorKeyMalformed = errors.New("usecase: malformed cursor ordering key")

// RFC3339Nano preserves PostgreSQL microseconds at page boundaries, and UTC keeps keys stable across session time zones.
func encodeTimeOrderKey(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func decodeTimeOrderKey(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}, errCursorKeyMalformed
	}
	return t, nil
}

func decodeIntOrderKey(s string) (int, error) {
	n, err := strconv.ParseInt(s, 10, 32)
	if err != nil {
		return 0, errCursorKeyMalformed
	}
	return int(n), nil
}

func firstLastCursor[T any](rows []T, id func(T) string) (start, end string) {
	if len(rows) == 0 {
		return "", ""
	}
	return id(rows[0]), id(rows[len(rows)-1])
}

func derefOr[T any](p *T, def T) T {
	if p != nil {
		return *p
	}
	return def
}

// Normalizing here keeps the count and page filters in sync.
func normalizeSearch(search *string) *string {
	if search == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*search)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
