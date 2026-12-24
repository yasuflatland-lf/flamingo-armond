package logging_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"

	"github.com/rotisserie/eris"

	"backend/internal/logging"
)

func newJSONLogger(buf *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

func decodeRecord(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	var rec map[string]any
	if err := json.Unmarshal(buf.Bytes(), &rec); err != nil {
		t.Fatalf("decode JSON record: %v", err)
	}
	return rec
}

var logCases = []struct {
	log   func(context.Context, *slog.Logger, string, error, ...slog.Attr)
	level string
}{
	{logging.LogError, "ERROR"},
	{logging.LogWarn, "WARN"},
}

func TestLogErrorAndLogWarn_AttachesErisChain(t *testing.T) {
	for _, tc := range logCases {
		t.Run(tc.level, func(t *testing.T) {
			buf := &bytes.Buffer{}
			logger := newJSONLogger(buf)

			root := eris.New("inner failure")
			wrapped := eris.Wrap(root, "outer context")

			tc.log(context.Background(), logger, "test event", wrapped)

			rec := decodeRecord(t, buf)
			if rec["level"] != tc.level {
				t.Errorf("expected level=%s, got %v", tc.level, rec["level"])
			}
			if rec["msg"] != "test event" {
				t.Errorf("expected msg='test event', got %v", rec["msg"])
			}
			chain, ok := rec["error_chain"]
			if !ok {
				t.Fatalf("error_chain attribute missing: %v", rec)
			}
			chainMap, ok := chain.(map[string]any)
			if !ok {
				t.Fatalf("expected error_chain to be a JSON object, got %T", chain)
			}
			if _, hasRoot := chainMap["root"]; !hasRoot {
				t.Errorf("expected error_chain.root, got %v", chainMap)
			}
		})
	}
}

func TestLogErrorAndLogWarn_PlainErrorStillLogged(t *testing.T) {
	for _, tc := range logCases {
		t.Run(tc.level, func(t *testing.T) {
			buf := &bytes.Buffer{}
			logger := newJSONLogger(buf)

			tc.log(context.Background(), logger, "plain", errors.New("oops"))
			if got := bytes.Count(buf.Bytes(), []byte("\n")); got != 1 {
				t.Fatalf("log lines = %d, want 1", got)
			}
			if !bytes.Contains(buf.Bytes(), []byte("oops")) {
				t.Errorf("missing error text in %s", buf.String())
			}
			rec := decodeRecord(t, buf)
			if rec["level"] != tc.level {
				t.Errorf("expected level=%s, got %v", tc.level, rec["level"])
			}
			if rec["msg"] != "plain" {
				t.Errorf("msg mismatch: %v", rec)
			}
		})
	}
}

func TestLogErrorAndLogWarn_NilErrorIsNoop(t *testing.T) {
	for _, tc := range logCases {
		t.Run(tc.level, func(t *testing.T) {
			buf := &bytes.Buffer{}
			logger := newJSONLogger(buf)

			tc.log(context.Background(), logger, "should not log", nil)
			if buf.Len() != 0 {
				t.Errorf("expected empty buffer for nil error, got %s", buf.String())
			}
		})
	}
}

func TestLogError_NilLoggerUsesDefault(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(newJSONLogger(&buf))
	t.Cleanup(func() { slog.SetDefault(prev) })

	logging.LogError(context.Background(), nil, "msg", errors.New("boom"))

	rec := decodeRecord(t, &buf)
	if rec["msg"] != "msg" || rec["error_chain"] == nil {
		t.Errorf("expected msg and error_chain, got %v", rec)
	}
}
