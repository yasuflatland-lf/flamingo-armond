package gqlerr_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/vektah/gqlparser/v2/gqlerror"

	"backend/internal/gqlerr"
	"backend/internal/gqlerr/gqlerrtest"
)

func extString(t *testing.T, e *gqlerror.Error, key string) string {
	t.Helper()
	v, _ := e.Extensions[key].(string)
	return v
}

func TestInternal_logsError(t *testing.T) {
	// Run serially because this test mutates the global slog default.
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelError})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	gqlerr.Internal(context.Background(), errors.New("boom"))

	var rec map[string]any
	if err := json.Unmarshal(buf.Bytes(), &rec); err != nil {
		t.Fatalf("decode log record: %v", err)
	}
	if rec["msg"] != "internal error" {
		t.Errorf("msg = %v, want internal error", rec["msg"])
	}
	if !strings.Contains(buf.String(), "boom") {
		t.Errorf("expected log to contain %q, got %q", "boom", buf.String())
	}
}

func TestIsCode(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		err  error
		code gqlerr.Code
		want bool
	}{
		{"matching code", gqlerr.Unauthenticated(), gqlerr.CodeUnauthenticated, true},
		{"plain error", errors.New("plain"), gqlerr.CodeUnauthenticated, false},
		{"nil extensions", &gqlerror.Error{Message: "x"}, gqlerr.CodeInternal, false},
		{"empty code", gqlerr.Unauthenticated(), "", false},
		{"forbidden", gqlerr.NewForbidden("x"), gqlerr.CodeForbidden, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := gqlerrtest.IsCode(tc.err, tc.code); got != tc.want {
				t.Errorf("IsCode(%v, %q) = %v, want %v", tc.err, tc.code, got, tc.want)
			}
		})
	}
}

func TestRecoverFunc(t *testing.T) {
	// Run serially because this test mutates the global slog default.
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	ctx := context.Background()
	raw := gqlerr.RecoverFunc(ctx, "deliberate panic")

	if raw == nil {
		t.Fatal("RecoverFunc returned nil")
	}
	got, ok := raw.(*gqlerror.Error)
	if !ok {
		t.Fatalf("RecoverFunc returned %T, want *gqlerror.Error", raw)
	}
	if code := extString(t, got, "code"); code != "INTERNAL" {
		t.Errorf("extensions.code = %q, want INTERNAL", code)
	}
	if got.Message != "internal server error" {
		t.Errorf("Message = %q, want %q", got.Message, "internal server error")
	}
	if !strings.Contains(buf.String(), "graphql: panic recovered") {
		t.Errorf("expected log to contain panic message, got %q", buf.String())
	}
	for _, want := range []string{"deliberate panic", "goroutine "} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("expected log to contain %q, got %q", want, buf.String())
		}
	}
}
