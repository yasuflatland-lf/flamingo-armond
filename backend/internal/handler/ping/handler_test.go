package ping

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/require"
)

type fakePingRepo struct {
	inserted bool
	err      error
	calls    int
}

func (f *fakePingRepo) Touch(context.Context) (bool, error) {
	f.calls++
	return f.inserted, f.err
}

const testToken = "secret-token"

func newTestContext(e *echo.Echo, token string) (*echo.Context, *httptest.ResponseRecorder) {
	req := httptest.NewRequest(http.MethodPost, "/internal/ping", nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	return c, rec
}

func TestNew_PanicsOnEmptyToken(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic on empty token, got none")
		}
	}()
	_ = New(&fakePingRepo{}, "")
}

func TestHandler_Touch_Created(t *testing.T) {
	repo := &fakePingRepo{inserted: true}
	c, rec := newTestContext(echo.New(), testToken)
	require.NoError(t, New(repo, testToken).Handle(c))
	require.Equal(t, 1, repo.calls)
	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, `{"action":"created","count":1}`, rec.Body.String())
}

func TestHandler_Touch_Updated(t *testing.T) {
	repo := &fakePingRepo{}
	c, rec := newTestContext(echo.New(), testToken)
	require.NoError(t, New(repo, testToken).Handle(c))
	require.Equal(t, 1, repo.calls)
	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, `{"action":"updated","count":1}`, rec.Body.String())
}

func TestHandler_Unauthorized_NoHeader(t *testing.T) {
	e := echo.New()
	h := New(&fakePingRepo{}, testToken)
	c, rec := newTestContext(e, "")

	if err := h.Handle(c); err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if !strings.Contains(rec.Body.String(), `"error":"unauthorized"`) {
		t.Errorf("body %q missing error:unauthorized", rec.Body.String())
	}
}

func TestHandler_Unauthorized_WrongToken(t *testing.T) {
	e := echo.New()
	h := New(&fakePingRepo{}, testToken)
	c, rec := newTestContext(e, "wrong")

	if err := h.Handle(c); err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestHandler_Unauthorized_MalformedHeader(t *testing.T) {
	e := echo.New()
	h := New(&fakePingRepo{}, testToken)
	req := httptest.NewRequest(http.MethodPost, "/internal/ping", nil)
	req.Header.Set("Authorization", "foo bar baz")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	if err := h.Handle(c); err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestHandler_Touch_RepoError(t *testing.T) {
	e := echo.New()
	h := New(&fakePingRepo{err: errors.New("boom")}, testToken)
	c, rec := newTestContext(e, testToken)

	if err := h.Handle(c); err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"error":"internal server error"`) {
		t.Errorf("body %q missing sanitized error message", body)
	}
	if strings.Contains(body, "boom") {
		t.Errorf("body %q must not contain raw error string", body)
	}
}

func TestHandler_RateLimiter_429(t *testing.T) {
	e := echo.New()
	repo := &fakePingRepo{}
	h := New(repo, testToken)

	// Register route with rate limiter to get real middleware chain.
	e.POST("/internal/ping", h.Handle, h.RateLimiter())

	got200 := false
	got429 := false
	for i := 0; i < 10; i++ {
		req := httptest.NewRequest(http.MethodPost, "/internal/ping", nil)
		req.Header.Set("Authorization", "Bearer "+testToken)
		// Use a fixed IP so all requests share the same rate-limiter bucket.
		req.Header.Set("X-Real-IP", "192.0.2.1")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code == http.StatusOK {
			got200 = true
		}
		if rec.Code == http.StatusTooManyRequests {
			got429 = true
			break
		}
	}
	if !got200 {
		t.Error("expected at least one 200 from initial requests, got none")
	}
	if !got429 {
		t.Error("expected at least one 429 after 10 rapid requests, got none")
	}
}
