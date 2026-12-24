package usecase

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"backend/internal/usecase/ucerr"
)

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
	after := idCursor(cursorIDA)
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
}

func TestRequirePageCursor_NonCanonicalID_InvalidCursor(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"not-a-uuid", "{" + cursorIDA + "}", strings.ReplaceAll(cursorIDA, "-", ""), "urn:uuid:" + cursorIDA} {
		got, present, err := requirePageCursor(idCursor(id), "before")
		assertValidationError(t, err, "before", "invalid cursor")
		require.False(t, present)
		require.Zero(t, got)
	}
}

func TestRequirePageCursor_UpperCaseID_IsLowerCased(t *testing.T) {
	t.Parallel()
	raw := orderedCursor(strings.ToUpper(cardCursorID), cardOrdering, "key")
	before := *raw
	got, present, err := requirePageCursor(raw, "after")
	require.NoError(t, err)
	require.True(t, present)
	require.Equal(t, before, *raw)
	before.ID = cardCursorID
	require.Equal(t, before, got)
}
