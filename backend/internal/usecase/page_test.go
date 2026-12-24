package usecase

import (
	"errors"
	"testing"
	"time"

	"backend/internal/usecase/ucerr"
)

func TestAssemblePage_TotalCountOnlyRequestNoTrim(t *testing.T) {
	t.Parallel()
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
	after := idCursor("cursor")
	clampCalled := false
	_, err := resolveRelayPage(nil, after,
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

func TestEncodeTimeOrderKey_NormalizesToUTC(t *testing.T) {
	t.Parallel()

	value := time.Date(2024, 1, 2, 3, 4, 5, 0, time.FixedZone("UTC+9", 9*60*60))
	if got := encodeTimeOrderKey(value); got != "2024-01-01T18:04:05Z" {
		t.Fatalf("encodeTimeOrderKey = %q, want 2024-01-01T18:04:05Z", got)
	}
}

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
			raw := &PageCursor{Malformed: true}
			got, present, err := requirePageCursor(raw, "after")
			var ve *ucerr.ValidationError
			if !errors.As(err, &ve) || ve.Field != "after" || ve.Message != "invalid cursor" {
				t.Fatalf("want ValidationError for after, got %+v", err)
			}
			if present || got != (PageCursor{}) {
				t.Fatalf("want absent cursor with zero payload, got present=%v payload=%+v", present, got)
			}
		})
	}

	for _, tc := range []struct {
		name string
		raw  *PageCursor
	}{
		{"nil", nil},
		{"empty", &PageCursor{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, present, err := requirePageCursor(tc.raw, "after")
			if err != nil || present || got != (PageCursor{}) {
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

func TestFirstLastCursor_IDAccessorAppliesCast(t *testing.T) {
	t.Parallel()

	type idNewtype string
	rows := []idNewtype{"first", "mid", "last"}
	start, end := firstLastCursor(rows, func(v idNewtype) string { return string(v) })
	if start != "first" || end != "last" {
		t.Fatalf("got (%q, %q), want (first, last)", start, end)
	}
}
