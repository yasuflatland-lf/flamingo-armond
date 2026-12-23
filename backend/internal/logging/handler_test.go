package logging_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"backend/internal/logging"
)

func fixedLookup(id string) logging.ContextLookup {
	return func(_ context.Context) string { return id }
}

func emptyLookup(_ context.Context) string { return "" }

func newBufLogger(buf *bytes.Buffer, lookup logging.ContextLookup) *slog.Logger {
	inner := slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug})
	return slog.New(logging.NewContextHandler(inner, lookup))
}

func decodeJSON(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		t.Fatalf("JSON decode failed: %v\nraw: %s", err, buf.String())
	}
	return m
}

func TestContextHandler_RequestIDPresentInContext(t *testing.T) {
	const wantID = "test-request-id-001"
	buf := &bytes.Buffer{}
	logger := newBufLogger(buf, fixedLookup(wantID))

	logger.InfoContext(context.Background(), "hello")

	rec := decodeJSON(t, buf)
	got, ok := rec["request_id"]
	if !ok {
		t.Fatalf("expected request_id attribute in log record, got %v", rec)
	}
	if got != wantID {
		t.Errorf("request_id: want %q, got %q", wantID, got)
	}
}

func TestContextHandler_NoRequestIDInBareCtx(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := newBufLogger(buf, emptyLookup)

	logger.InfoContext(context.Background(), "hello")

	rec := decodeJSON(t, buf)
	if _, ok := rec["request_id"]; ok {
		t.Errorf("expected no request_id attribute, but found one: %v", rec["request_id"])
	}
}

func TestContextHandler_WithAttrsAndWithGroupPreserveRequestID(t *testing.T) {
	const wantID = "propagated-id-42"

	t.Run("WithAttrs", func(t *testing.T) {
		buf := &bytes.Buffer{}
		logger := newBufLogger(buf, fixedLookup(wantID))
		child := logger.With("component", "test")
		child.InfoContext(context.Background(), "via with-attrs")

		rec := decodeJSON(t, buf)
		if got, ok := rec["request_id"]; !ok || got != wantID {
			t.Errorf("WithAttrs: request_id want %q, got %v (present=%v)", wantID, got, ok)
		}
		if rec["component"] != "test" {
			t.Errorf("WithAttrs: expected component=test, got %v", rec["component"])
		}
	})

	t.Run("WithGroup", func(t *testing.T) {
		buf := &bytes.Buffer{}
		inner := slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug})
		base := logging.NewContextHandler(inner, fixedLookup(wantID))
		grouped := base.WithGroup("grp")
		logger := slog.New(grouped)
		logger.InfoContext(context.Background(), "via with-group", slog.String("k", "v"))

		rec := decodeJSON(t, buf)
		grpObj, ok := rec["grp"].(map[string]any)
		if !ok {
			t.Fatalf("WithGroup: expected 'grp' key to be a JSON object, got %T (%v)", rec["grp"], rec)
		}
		if got, present := grpObj["request_id"]; !present || got != wantID {
			t.Errorf("WithGroup: request_id want %q inside grp, got %v (present=%v)", wantID, got, present)
		}
	})
}

func TestContextHandler_NilLookupLogsWithoutRequestID(t *testing.T) {
	var buf bytes.Buffer
	logger := newBufLogger(&buf, nil)
	logger.InfoContext(context.Background(), "hello")

	rec := decodeJSON(t, &buf)
	if _, ok := rec["request_id"]; ok {
		t.Errorf("unexpected request_id in %v", rec)
	}
}

func TestContextHandler_EnabledFollowsInnerLevel(t *testing.T) {
	var buf bytes.Buffer
	inner := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})
	logger := slog.New(logging.NewContextHandler(inner, emptyLookup))
	ctx := context.Background()
	logger.DebugContext(ctx, "debug")
	if buf.Len() != 0 {
		t.Fatalf("unexpected debug log: %s", buf.String())
	}
	logger.InfoContext(ctx, "info")
	if rec := decodeJSON(t, &buf); rec["msg"] != "info" {
		t.Errorf("expected info log, got %v", rec)
	}
}
