package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"pgregory.net/rapid"

	mw "backend/internal/middleware"
)

func TestRequestID_Property_KeepsHeaderWithinLimitElseGenerates(t *testing.T) {
	t.Parallel()
	lengths := rapid.OneOf(rapid.SampledFrom([]int{0, 1, 127, 128, 129}), rapid.IntRange(0, 300))
	chars := rapid.RuneFrom([]rune("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-"))
	rapid.Check(t, func(t *rapid.T) {
		n := lengths.Draw(t, "length")
		upstreamID := string(rapid.SliceOfN(chars, n, n).Draw(t, "upstreamID"))
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set(mw.RequestIDHeader, upstreamID)

		e := echo.New()
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		var capturedID string
		handler := mw.RequestID()(func(c *echo.Context) error {
			capturedID = mw.RequestIDFromContext(c.Request().Context())
			return nil
		})

		if err := handler(c); err != nil {
			t.Fatalf("middleware error: %v", err)
		}

		if responseID := rec.Header().Get(mw.RequestIDHeader); responseID != capturedID {
			t.Fatalf("context ID %q != response header ID %q", capturedID, responseID)
		}
		if n >= 1 && n <= 128 {
			if capturedID != upstreamID {
				t.Fatalf("context ID = %q, want %q", capturedID, upstreamID)
			}
		} else if capturedID == "" || capturedID == upstreamID {
			t.Fatalf("expected a new non-empty ID for length %d, got %q", n, capturedID)
		}
	})
}

func TestRequestIDFromContext_BareCtx(t *testing.T) {
	got := mw.RequestIDFromContext(context.Background())
	if got != "" {
		t.Errorf("expected empty string from bare context, got %q", got)
	}
}
