package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"backend/graph/resolver"
	"backend/internal/handler/ping"
)

func TestRouter_QueryHasDeadline(t *testing.T) {
	var captured context.Context
	auth := func(_ echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			captured = c.Request().Context()
			return nil
		}
	}
	e := newRouter(&resolver.Resolver{}, stubDisplayNameGate{}, auth, loaderDeps{}, ping.New(nil, "test-token"), nil, false)
	req := httptest.NewRequest(http.MethodPost, "/query", nil)
	start := time.Now()
	e.ServeHTTP(httptest.NewRecorder(), req)
	if captured == nil {
		t.Fatal("auth middleware did not run")
	}
	deadline, ok := captured.Deadline()
	if !ok {
		t.Fatal("/query has no deadline at authentication")
	}
	if deadline.Before(start.Add(30*time.Second)) || deadline.After(time.Now().Add(30*time.Second)) {
		t.Fatalf("/query deadline = %v, want 30s from middleware entry", deadline)
	}
}

func TestRouter_HealthHasNoDeadline(t *testing.T) {
	e := newRouter(&resolver.Resolver{}, stubDisplayNameGate{}, func(next echo.HandlerFunc) echo.HandlerFunc { return next }, loaderDeps{}, ping.New(nil, "test-token"), nil, false)
	var middlewareRan bool
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			err := next(c)
			middlewareRan = true
			if deadline, ok := c.Request().Context().Deadline(); ok {
				t.Errorf("/health has unexpected deadline %v", deadline)
			}
			return err
		}
	})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if !middlewareRan {
		t.Fatal("/health deadline check middleware did not run")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("/health status = %d, want 200", rec.Code)
	}
}

func TestQueryTimeout_LeavesRoomForResponse(t *testing.T) {
	if gap := httpWriteTimeout - queryTimeout; gap < 5*time.Second {
		t.Fatalf("response window = %v, want at least 5s", gap)
	}
}
