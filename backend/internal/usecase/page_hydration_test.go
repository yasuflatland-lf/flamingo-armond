package usecase

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"testing"

	"backend/internal/cursor"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"

	"github.com/rotisserie/eris"
)

const (
	hydrationTestID    = "row-1"
	hydrationTestField = "after"
	hydrationTestWrap  = "usecase: test: hydrate cursor"
)

type hydrationTestRow struct {
	position int
}

type hydrationTestCursor struct {
	id       string
	position int
}

func newTestCursorHydration(t *testing.T) cursorHydration[hydrationTestRow, hydrationTestCursor] {
	t.Helper()
	return cursorHydration[hydrationTestRow, hydrationTestCursor]{
		ordering: PageOrdering{OrderBy: "position", Direction: "ASC"},
		find: func(ctx context.Context, id string) (hydrationTestRow, error) {
			if ctx != t.Context() || id != hydrationTestID {
				t.Fatalf("find got context %v and ID %q, want the test context and %q", ctx, id, hydrationTestID)
			}
			return hydrationTestRow{position: 12}, nil
		},
		newCursor: func(id string) *hydrationTestCursor {
			return &hydrationTestCursor{id: id}
		},
		applyKey: func(c *hydrationTestCursor, key string) error {
			position, err := decodeIntOrderKey(key)
			c.position = position
			return err
		},
		fromRow: func(c *hydrationTestCursor, row hydrationTestRow) {
			c.position = row.position
		},
		infraWrap: hydrationTestWrap,
	}
}

func requireHydrationValidation(t *testing.T, got *hydrationTestCursor, err error, message string) {
	t.Helper()
	var ve *ucerr.ValidationError
	if got != nil || !errors.As(err, &ve) || ve.Field != hydrationTestField || ve.Message != message {
		t.Fatalf("want nil cursor and ValidationError(%q, %q), got %+v, %v", hydrationTestField, message, got, err)
	}
}

func TestResolveHydratedCursor_AbsentReturnsNil(t *testing.T) {
	t.Parallel()
	empty := ""
	for _, raw := range []*string{nil, &empty} {
		got, err := resolveHydratedCursor(t.Context(), raw, hydrationTestField, cursorHydration[hydrationTestRow, hydrationTestCursor]{})
		if got != nil || err != nil {
			t.Fatalf("want nil cursor and nil error, got %+v, %v", got, err)
		}
	}
}

func TestResolveHydratedCursor_MalformedIsInvalidCursor(t *testing.T) {
	t.Parallel()
	raw := "v2:!!!"
	got, err := resolveHydratedCursor(t.Context(), &raw, hydrationTestField, cursorHydration[hydrationTestRow, hydrationTestCursor]{})
	requireHydrationValidation(t, got, err, "invalid cursor")
}

func TestResolveHydratedCursor_OrderingMismatchRejected(t *testing.T) {
	t.Parallel()
	raw := cursor.EncodeV2(cursor.Payload{ID: hydrationTestID, OrderBy: "position", Direction: "DESC", OrderKey: "7"})
	h := cursorHydration[hydrationTestRow, hydrationTestCursor]{
		ordering: PageOrdering{OrderBy: "position", Direction: "ASC"},
	}
	got, err := resolveHydratedCursor(t.Context(), &raw, hydrationTestField, h)
	requireHydrationValidation(t, got, err, "cursor does not match the requested ordering")
}

func TestResolveHydratedCursor_NotFoundIsCursorNotFound(t *testing.T) {
	t.Parallel()
	raw := cursor.Encode(hydrationTestID)
	h := cursorHydration[hydrationTestRow, hydrationTestCursor]{
		find: func(context.Context, string) (hydrationTestRow, error) {
			return hydrationTestRow{}, eris.Wrap(repository.ErrNotFound, "lookup failed")
		},
	}
	got, err := resolveHydratedCursor(t.Context(), &raw, hydrationTestField, h)
	requireHydrationValidation(t, got, err, "cursor not found")
}

func TestResolveHydratedCursor_OutOfScopeRejectedOnV2(t *testing.T) {
	t.Parallel()
	h := newTestCursorHydration(t)
	h.inScope = func(row hydrationTestRow) bool { return row.position == 0 }
	h.applyKey = func(*hydrationTestCursor, string) error {
		t.Fatal("applyKey called before rejecting an out-of-scope cursor")
		return nil
	}
	raw := cursor.EncodeV2(cursor.Payload{ID: hydrationTestID, OrderBy: "position", Direction: "ASC", OrderKey: "7"})
	got, err := resolveHydratedCursor(t.Context(), &raw, hydrationTestField, h)
	requireHydrationValidation(t, got, err, "cursor not found")
}

func TestResolveHydratedCursor_OutOfScopeRejectedOnV1(t *testing.T) {
	t.Parallel()
	h := newTestCursorHydration(t)
	h.inScope = func(row hydrationTestRow) bool { return row.position == 0 }
	raw := cursor.Encode(hydrationTestID)
	got, err := resolveHydratedCursor(t.Context(), &raw, hydrationTestField, h)
	requireHydrationValidation(t, got, err, "cursor not found")
}

func TestResolveHydratedCursor_V2UsesEmbeddedKeyNotRow(t *testing.T) {
	t.Parallel()
	h := newTestCursorHydration(t)
	h.fromRow = func(*hydrationTestCursor, hydrationTestRow) {
		t.Fatal("fromRow called for a v2 cursor")
	}
	raw := cursor.EncodeV2(cursor.Payload{ID: hydrationTestID, OrderBy: "position", Direction: "ASC", OrderKey: "7"})
	got, err := resolveHydratedCursor(t.Context(), &raw, hydrationTestField, h)
	want := hydrationTestCursor{id: hydrationTestID, position: 7}
	if err != nil || got == nil || *got != want {
		t.Fatalf("want cursor %+v and nil error, got %+v, %v", want, got, err)
	}
}

func TestResolveHydratedCursor_V1FallsBackToRow(t *testing.T) {
	t.Parallel()
	h := newTestCursorHydration(t)
	h.applyKey = func(*hydrationTestCursor, string) error {
		t.Fatal("applyKey called for a v1 cursor")
		return nil
	}
	raw := cursor.Encode(hydrationTestID)
	got, err := resolveHydratedCursor(t.Context(), &raw, hydrationTestField, h)
	want := hydrationTestCursor{id: hydrationTestID, position: 12}
	if err != nil || got == nil || *got != want {
		t.Fatalf("want cursor %+v and nil error, got %+v, %v", want, got, err)
	}
}

func TestResolveHydratedCursor_MalformedV2KeyIsInvalidCursor(t *testing.T) {
	t.Parallel()
	h := newTestCursorHydration(t)
	raw := cursor.EncodeV2(cursor.Payload{ID: hydrationTestID, OrderBy: "position", Direction: "ASC", OrderKey: "bad-key"})
	got, err := resolveHydratedCursor(t.Context(), &raw, hydrationTestField, h)
	requireHydrationValidation(t, got, err, "invalid cursor")
}

func TestResolveHydratedCursor_InfraErrorWrappedWithLabel(t *testing.T) {
	t.Parallel()
	raw := cursor.Encode(hydrationTestID)
	cause := errors.New("database unavailable")
	h := cursorHydration[hydrationTestRow, hydrationTestCursor]{
		find: func(context.Context, string) (hydrationTestRow, error) {
			return hydrationTestRow{}, cause
		},
		infraWrap: hydrationTestWrap,
	}
	got, err := resolveHydratedCursor(t.Context(), &raw, hydrationTestField, h)
	wantMessage := hydrationTestWrap + ": " + cause.Error()
	if got != nil || !errors.Is(err, cause) || err.Error() != wantMessage {
		t.Fatalf("want nil cursor and wrapped error %q, got %+v, %v", wantMessage, got, err)
	}
}

func TestResolveHydratedCursor_ContextErrorPassesThroughUnwrapped(t *testing.T) {
	t.Parallel()
	raw := cursor.Encode(hydrationTestID)
	for _, cause := range []error{context.Canceled, context.DeadlineExceeded} {
		h := cursorHydration[hydrationTestRow, hydrationTestCursor]{
			find: func(context.Context, string) (hydrationTestRow, error) {
				return hydrationTestRow{}, cause
			},
			infraWrap: hydrationTestWrap,
		}
		got, err := resolveHydratedCursor(t.Context(), &raw, hydrationTestField, h)
		if got != nil || err != cause {
			t.Fatalf("want nil cursor and exact error %v, got %+v, %v", cause, got, err)
		}
	}
}

func TestOrderKeysOf_SkipsNotOK(t *testing.T) {
	t.Parallel()
	rows := []*hydrationTestCursor{{id: "a", position: 7}, nil, {id: "b", position: 0}}
	got := orderKeysOf(rows, func(row *hydrationTestCursor) (id, key string, ok bool) {
		if row == nil {
			return "invalid", "invalid", false
		}
		return row.id, fmt.Sprint(row.position), true
	})
	want := map[string]string{"a": "7", "b": "0"}
	if !maps.Equal(got, want) {
		t.Fatalf("OrderKeys = %v, want %v", got, want)
	}
}
