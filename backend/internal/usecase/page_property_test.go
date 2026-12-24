package usecase

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

var genPageArg = rapid.OneOf(
	rapid.IntRange(-3, maxPageSize+3),
	rapid.SampledFrom([]int{math.MinInt, -1, 0, 1, maxPageSize, maxPageSize + 1, math.MaxInt}),
)

func TestTrimAndDetect_Property_TrimsOnlyOverflow(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		items := rapid.SliceOfN(rapid.Int(), 0, 30).Draw(t, "items")
		if rapid.IntRange(0, 9).Draw(t, "nil") == 0 {
			items = nil
		}
		want := rapid.IntRange(-3, 35).Draw(t, "want")

		got, more := TrimAndDetect(items, want)
		if want > 0 && len(items) > want {
			require.True(t, more)
			require.Equal(t, items[:want], got)
			return
		}
		require.False(t, more)
		require.Equal(t, items == nil, got == nil)
		require.Equal(t, items, got)
	})
}

func TestAssemblePage_Property_PlusOneFetch(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		first := 0
		if rapid.Bool().Draw(t, "forward") {
			first = rapid.IntRange(1, 20).Draw(t, "first")
		}
		hasAfter := rapid.Bool().Draw(t, "hasAfter")
		rows := rapid.SliceOfN(rapid.Int(), 0, 22).Draw(t, "rows")

		calls := 0
		items, hasNext, hasPrev, err := assemblePage(first, hasAfter, func(want int) ([]int, error) {
			calls++
			require.Equal(t, first+min(first, 1), want)
			return slices.Clone(rows), nil
		})
		require.NoError(t, err)
		require.Equal(t, 1, calls)
		if first > 0 {
			wantItems, wantNext := TrimAndDetect(rows, first)
			require.Equal(t, wantItems, items)
			require.Equal(t, [2]bool{wantNext, hasAfter}, [2]bool{hasNext, hasPrev})
			return
		}
		require.Equal(t, rows, items)
		require.False(t, hasNext || hasPrev)
	})
}

func TestValidateRelayArgs_Property_AfterRequiresPositiveFirst(t *testing.T) {
	t.Parallel()
	for _, first := range []*int{nil, intPtr(math.MinInt), intPtr(-1), intPtr(0), intPtr(1), intPtr(math.MaxInt)} {
		for _, after := range []*PageCursor{nil, {}, idCursor(cursorIDC)} {
			err := validateRelayArgs(first, after)
			if after == nil || (first != nil && *first > 0) {
				require.NoError(t, err, "first=%v after=%v", first, after)
				continue
			}
			var ve *ucerr.ValidationError
			require.True(t, errors.As(err, &ve), "first=%v after=%v: got %v", first, after, err)
			require.Equal(t, [2]string{"after", "after requires first"}, [2]string{ve.Field, ve.Message})
		}
	}
}

func TestResolvePageSize_Property_StandardClampsAdminRejects(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		var first *int
		if rapid.Bool().Draw(t, "set") {
			v := genPageArg.Draw(t, "first")
			first = &v
		}
		std, serr := resolveStandardPageSize(first)
		adm, aerr := resolveAdminPageSize(first)
		require.NoError(t, serr)
		if first == nil {
			require.Equal(t, [2]int{defaultPageSize, maxPageSize}, [2]int{std, adm})
			require.NoError(t, aerr)
			return
		}
		require.Equal(t, min(max(*first, 0), maxPageSize), std)
		if *first < 0 || *first > maxPageSize {
			var ve *ucerr.ValidationError
			require.True(t, errors.As(aerr, &ve), "admin must reject %d", *first)
			require.Equal(t, "first", ve.Field)
			return
		}
		require.NoError(t, aerr)
		require.Equal(t, *first, adm)
	})
}

func TestCardOrderKey_Property_RoundTrip(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		micros := rapid.Int64Range(-62135596800000000, 253402300799999999).Draw(t, "micros")
		card := &domain.Card{CreatedAt: time.UnixMicro(micros).UTC(), Position: int(rapid.Int32().Draw(t, "position"))}
		var got repository.CardCursor
		require.NoError(t, applyCardOrderKey(&got, cardOrderKey(card)))
		require.Equal(t, card.CreatedAt, got.CreatedAt)
		require.Equal(t, card.Position, got.Position)
	})
}

func TestOrderKeyCodecs_Property_RoundTrip(t *testing.T) {
	t.Parallel()
	locations := rapid.SampledFrom([]*time.Location{
		time.UTC, time.FixedZone("JST", 9*3600), time.FixedZone("", -(3*3600 + 30*60)), time.FixedZone("", 14*3600),
	})
	rapid.Check(t, func(t *rapid.T) {
		sec := rapid.Int64Range(-62135596800, 253402300799).Draw(t, "sec")
		ns := rapid.Int64Range(0, 999999999).Draw(t, "ns")
		want := time.Unix(sec, ns).In(locations.Draw(t, "location"))
		got, err := decodeTimeOrderKey(encodeTimeOrderKey(want))
		require.NoError(t, err)
		require.True(t, got.Equal(want), "decoded %v, want %v", got, want)

		n := int(rapid.Int32().Draw(t, "n"))
		decoded, err := decodeIntOrderKey(strconv.Itoa(n))
		require.NoError(t, err)
		require.Equal(t, n, decoded)
	})
}

var (
	genCursorField     = rapid.SampledFrom([]string{"after", "before"})
	genCursorOrderBy   = rapid.SampledFrom([]string{"updated_at", "position", "sort_order", "id", ""})
	genCursorDirection = rapid.SampledFrom([]string{"ASC", "DESC", ""})
)

func drawCursorOrderingPayload(t *rapid.T) PageCursor {
	return PageCursor{
		HasOrdering: rapid.Bool().Draw(t, "hasOrdering"),
		Ordering: PageOrdering{OrderBy: genCursorOrderBy.Draw(t, "orderBy"),
			Direction: genCursorDirection.Draw(t, "direction")},
	}
}

func TestRequireCursorOrdering_Property_RejectsIffOrderingDiffers(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		p := drawCursorOrderingPayload(t)
		req := PageOrdering{
			OrderBy:   genCursorOrderBy.Draw(t, "requestedOrderBy"),
			Direction: genCursorDirection.Draw(t, "requestedDirection"),
		}
		field := genCursorField.Draw(t, "field")
		err := requireCursorOrdering(p, req, field)
		if !p.HasOrdering || (p.Ordering.OrderBy == req.OrderBy && p.Ordering.Direction == req.Direction) {
			require.NoError(t, err)
			return
		}
		var ve *ucerr.ValidationError
		require.ErrorAs(t, err, &ve)
		require.Equal(t, field, ve.Field)
	})
}

func TestRejectOrderedCursor_Property_RejectsIffHasOrdering(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		p := drawCursorOrderingPayload(t)
		field := genCursorField.Draw(t, "field")
		err := rejectOrderedCursor(p, field)
		if !p.HasOrdering {
			require.NoError(t, err)
			return
		}
		var ve *ucerr.ValidationError
		require.ErrorAs(t, err, &ve)
		require.Equal(t, field, ve.Field)
	})
}
