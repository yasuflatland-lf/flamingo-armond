package gqlerr_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/rotisserie/eris"
	"github.com/vektah/gqlparser/v2/gqlerror"

	"backend/internal/gqlerr"
	"backend/internal/gqlerr/gqlerrtest"
)

func extString(t *testing.T, e *gqlerror.Error, key string) string {
	t.Helper()
	v, _ := e.Extensions[key].(string)
	return v
}

func TestUnauthenticated(t *testing.T) {
	t.Parallel()

	got := gqlerr.Unauthenticated()

	if got.Message != "unauthenticated" {
		t.Errorf("Message = %q, want %q", got.Message, "unauthenticated")
	}
	if code := extString(t, got, "code"); code != "UNAUTHENTICATED" {
		t.Errorf("Extensions[code] = %q, want %q", code, "UNAUTHENTICATED")
	}
}

func TestBadUserInput(t *testing.T) {
	t.Parallel()

	got := gqlerr.BadUserInput("displayName", "too long")

	if got.Message != "too long" {
		t.Errorf("Message = %q, want %q", got.Message, "too long")
	}
	if code := extString(t, got, "code"); code != "BAD_USER_INPUT" {
		t.Errorf("Extensions[code] = %q, want %q", code, "BAD_USER_INPUT")
	}
	if field := extString(t, got, "field"); field != "displayName" {
		t.Errorf("Extensions[field] = %q, want %q", field, "displayName")
	}
}

func TestInternal_message(t *testing.T) {
	t.Parallel()

	got := gqlerr.Internal(context.Background(), errors.New("boom"))

	if got.Message != "internal server error" {
		t.Errorf("Message = %q, want %q", got.Message, "internal server error")
	}
	if code := extString(t, got, "code"); code != "INTERNAL" {
		t.Errorf("Extensions[code] = %q, want %q", code, "INTERNAL")
	}
	if strings.Contains(got.Message, "boom") {
		t.Errorf("client message must not expose underlying error, got %q", got.Message)
	}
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

func TestNewForbidden(t *testing.T) {
	t.Parallel()

	got := gqlerr.NewForbidden("access denied")

	if got.Message != "access denied" {
		t.Errorf("Message = %q, want %q", got.Message, "access denied")
	}
	if code := extString(t, got, "code"); code != "FORBIDDEN" {
		t.Errorf("Extensions[code] = %q, want %q", code, "FORBIDDEN")
	}
}

func TestInternal_VariadicAttrs(t *testing.T) {
	// Run serially because this test mutates the global slog default.
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelError})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	got := gqlerr.Internal(
		context.Background(),
		eris.New("test error"),
		slog.String("user_id", "u1"),
		slog.String("cardgroup_id", "cg1"),
	)

	if got.Extensions["code"] != "INTERNAL" {
		t.Errorf("Extensions[code] = %v, want %q", got.Extensions["code"], "INTERNAL")
	}

	var rec map[string]any
	if err := json.Unmarshal(buf.Bytes(), &rec); err != nil {
		t.Fatalf("decode log record: %v (raw: %s)", err, buf.String())
	}
	if rec["user_id"] != "u1" {
		t.Errorf("log record user_id = %v, want %q", rec["user_id"], "u1")
	}
	if rec["cardgroup_id"] != "cg1" {
		t.Errorf("log record cardgroup_id = %v, want %q", rec["cardgroup_id"], "cg1")
	}
	if rec["level"] != "ERROR" {
		t.Errorf("log record level = %v, want %q", rec["level"], "ERROR")
	}
	chain, ok := rec["error_chain"].(map[string]any)
	if !ok {
		t.Fatalf("error_chain is not a JSON object: %T", rec["error_chain"])
	}
	root, hasRoot := chain["root"].(map[string]any)
	if !hasRoot {
		t.Error("error_chain must have root entry (got external-only shape; stub may be using stdlib errors)")
	}
	if root != nil {
		if stack, _ := root["stack"].([]any); len(stack) == 0 {
			t.Error("error_chain.root.stack must contain at least one frame")
		}
	}
}

func TestCancelled(t *testing.T) {
	t.Parallel()

	got := gqlerr.Cancelled(context.Background(), nil)

	if got.Message != "request cancelled" {
		t.Errorf("Message = %q, want %q", got.Message, "request cancelled")
	}
	if code := extString(t, got, "code"); code != "CANCELLED" {
		t.Errorf("Extensions[code] = %q, want %q", code, "CANCELLED")
	}
	if !gqlerrtest.IsCode(got, gqlerr.CodeCancelled) {
		t.Error("IsCode should return true for CANCELLED code")
	}

	gotWithErr := gqlerr.Cancelled(context.Background(), context.Canceled)
	if gotWithErr.Message != "request cancelled" {
		t.Errorf("Message = %q, want %q", gotWithErr.Message, "request cancelled")
	}
	if code := extString(t, gotWithErr, "code"); code != "CANCELLED" {
		t.Errorf("Extensions[code] = %q, want %q", code, "CANCELLED")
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
