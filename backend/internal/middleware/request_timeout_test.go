package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/labstack/echo/v5"

	mw "backend/internal/middleware"
)

func TestRequestTimeout_CancelsContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/query", nil)
		c := echo.New().NewContext(req, httptest.NewRecorder())
		handler := mw.RequestTimeout(time.Second)(func(c *echo.Context) error {
			ctx := c.Request().Context()
			time.Sleep(time.Second - time.Nanosecond)
			if err := ctx.Err(); err != nil {
				t.Fatalf("context ended before deadline: %v", err)
			}
			time.Sleep(time.Nanosecond)
			synctest.Wait()
			if err := ctx.Err(); err != context.DeadlineExceeded {
				t.Fatalf("context error = %v, want DeadlineExceeded", err)
			}
			return nil
		})
		if err := handler(c); err != nil {
			t.Fatal(err)
		}
	})
}

func TestRequestTimeout_KeepsEarlierDeadline(t *testing.T) {
	deadline := time.Now().Add(time.Second)
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/query", nil)
	c := echo.New().NewContext(req, httptest.NewRecorder())
	handler := mw.RequestTimeout(time.Minute)(func(c *echo.Context) error {
		if got, ok := c.Request().Context().Deadline(); !ok || !got.Equal(deadline) {
			t.Fatalf("deadline = %v, want %v", got, deadline)
		}
		return nil
	})
	if err := handler(c); err != nil {
		t.Fatal(err)
	}
}
