package usecase

import (
	"errors"
	"testing"

	"backend/internal/cursor"
	"backend/internal/usecase/ucerr"
)

func TestAssemblePage_TotalCountOnlyRequestNoTrim(t *testing.T) {
	t.Parallel()
	// first=0 → fetch called with 0; nothing is trimmed and no flag is set.
	called := false
	items, hasNext, hasPrev, err := assemblePage(0, false,
		func(want int) ([]int, error) {
			called = true
			if want != 0 {
				t.Fatalf("want fetch(0), got fetch(%d)", want)
			}
			return []int{}, nil
		})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Fatal("want fetch invoked even for total-only request")
	}
	if len(items) != 0 || hasNext || hasPrev {
		t.Fatalf("want empty/no-flags, got items=%v hasNext=%v hasPrev=%v", items, hasNext, hasPrev)
	}
}

func TestAssemblePage_FetchErrorPropagates(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("boom")
	items, hasNext, hasPrev, err := assemblePage(2, false,
		func(want int) ([]int, error) {
			return nil, sentinel
		})
	if !errors.Is(err, sentinel) {
		t.Fatalf("want sentinel error propagated, got %v", err)
	}
	if items != nil || hasNext || hasPrev {
		t.Fatalf("want nil/no-flags on error, got items=%v hasNext=%v hasPrev=%v", items, hasNext, hasPrev)
	}
}

func TestResolveRelayPage_ValidArgsCallsClamp(t *testing.T) {
	t.Parallel()
	clampCalled := false
	first := 7
	pageFirst, err := resolveRelayPage(&first, nil,
		func(f *int) (int, error) {
			clampCalled = true
			return 7, nil
		})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !clampCalled {
		t.Fatal("want clamp invoked for valid args")
	}
	if pageFirst != 7 {
		t.Fatalf("want 7 from clamp, got %d", pageFirst)
	}
}

func TestResolveRelayPage_InvalidComboSkipsClamp(t *testing.T) {
	t.Parallel()
	// after without first → validateRelayArgs rejects it BEFORE the clamp runs
	// (preserving the validate-before-cursor ordering).
	after := "cursor"
	clampCalled := false
	_, err := resolveRelayPage(nil, &after,
		func(f *int) (int, error) {
			clampCalled = true
			return 0, nil
		})
	var ve *ucerr.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("want ValidationError for after without first, got %v", err)
	}
	if clampCalled {
		t.Fatal("want clamp NOT called when validation fails")
	}
}

// TestPageCursor_MalformedInputPins pins the malformed and absent input contracts
// outside the scope of the property tests in page_property_test.go.
// Unparseable time and integer order keys return errCursorKeyMalformed so callers
// map them to BAD_USER_INPUT instead of INTERNAL. Malformed v1/v2 envelopes return
// a ValidationError on "after" with a zero payload and present=false. A nil or
// empty cursor means "not specified" and returns present=false with no error.
func TestPageCursor_MalformedInputPins(t *testing.T) {
	t.Parallel()

	t.Run("malformed time key", func(t *testing.T) {
		if _, err := decodeTimeOrderKey("not-a-timestamp"); !errors.Is(err, errCursorKeyMalformed) {
			t.Fatalf("want errCursorKeyMalformed, got %v", err)
		}
	})
	t.Run("malformed integer key", func(t *testing.T) {
		if _, err := decodeIntOrderKey("not-an-int"); !errors.Is(err, errCursorKeyMalformed) {
			t.Fatalf("want errCursorKeyMalformed, got %v", err)
		}
	})

	for _, version := range []string{"v1", "v2"} {
		t.Run("malformed "+version, func(t *testing.T) {
			raw := version + ":!!!not-base64!!!"
			got, present, err := decodeCursorOrBadInput(&raw, "after")
			var ve *ucerr.ValidationError
			if !errors.As(err, &ve) || ve.Field != "after" {
				t.Fatalf("want ValidationError for after, got %+v", err)
			}
			if present || got != (cursor.Payload{}) {
				t.Fatalf("want absent cursor with zero payload, got present=%v payload=%+v", present, got)
			}
		})
	}

	for _, tc := range []struct {
		name string
		raw  *string
	}{
		{"nil", nil},
		{"empty", strPtr("")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, present, err := decodeCursorOrBadInput(tc.raw, "after")
			if err != nil || present || got != (cursor.Payload{}) {
				t.Fatalf("want absent cursor with zero payload and no error, got present=%v payload=%+v err=%v", present, got, err)
			}
		})
	}
}

func TestFirstLastCursor(t *testing.T) {
	t.Parallel()

	id := func(s string) string { return s }

	tests := []struct {
		name      string
		rows      []string
		wantStart string
		wantEnd   string
	}{
		{name: "empty -> empty, empty", rows: []string{}, wantStart: "", wantEnd: ""},
		{name: "nil -> empty, empty", rows: nil, wantStart: "", wantEnd: ""},
		{name: "single -> start == end", rows: []string{"only"}, wantStart: "only", wantEnd: "only"},
		{name: "multi -> first and last", rows: []string{"a", "b", "c"}, wantStart: "a", wantEnd: "c"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			start, end := firstLastCursor(tc.rows, id)
			if start != tc.wantStart {
				t.Fatalf("start: got %q, want %q", start, tc.wantStart)
			}
			if end != tc.wantEnd {
				t.Fatalf("end: got %q, want %q", end, tc.wantEnd)
			}
		})
	}
}

// TestFirstLastCursor_IDAccessorAppliesCast confirms the id accessor is applied
// to extract the raw string from a typed newtype element (mirroring the
// string(cg.ID) / string(u.ID) call shape at the cardgroup and admin-user sites).
func TestFirstLastCursor_IDAccessorAppliesCast(t *testing.T) {
	t.Parallel()

	type idNewtype string
	rows := []idNewtype{"first", "mid", "last"}
	start, end := firstLastCursor(rows, func(v idNewtype) string { return string(v) })
	if start != "first" || end != "last" {
		t.Fatalf("got (%q, %q), want (first, last)", start, end)
	}
}
