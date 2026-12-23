package notionsync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/rotisserie/eris"
	"github.com/stretchr/testify/require"

	"backend/internal/notion"
	"backend/internal/usecase"
)

type stubSyncUsecase struct {
	out   usecase.MasterNotionSyncOutput
	err   error
	calls int
	in    usecase.SyncToMasterInput
}

func (s *stubSyncUsecase) Sync(_ context.Context, in usecase.SyncToMasterInput) (usecase.MasterNotionSyncOutput, error) {
	s.calls++
	s.in = in
	if s.err != nil {
		return usecase.MasterNotionSyncOutput{}, s.err
	}
	return s.out, nil
}

// The fallback timer prevents the suite from hanging if the request context is never cancelled.
type blockingSyncUsecase struct {
	calls int
}

func (s *blockingSyncUsecase) Sync(ctx context.Context, _ usecase.SyncToMasterInput) (usecase.MasterNotionSyncOutput, error) {
	s.calls++
	select {
	case <-ctx.Done():
		return usecase.MasterNotionSyncOutput{}, ctx.Err()
	case <-time.After(2 * time.Second):
		return usecase.MasterNotionSyncOutput{}, errors.New("sync context was not cancelled within the deadline budget")
	}
}

func TestHandle_SyncExceedsDeadline_Returns504(t *testing.T) {
	t.Parallel()

	uc := &blockingSyncUsecase{}
	h := New(uc, Config{Token: "secret"})
	h.syncTimeout = 20 * time.Millisecond

	req := httptest.NewRequest(http.MethodPost, "/internal/notion-sync", strings.NewReader(""))
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	e := echo.New()
	c := e.NewContext(req, rec)

	if err := h.Handle(c); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("status = %d, want 504", rec.Code)
	}
	if uc.calls != 1 {
		t.Fatalf("usecase calls = %d, want 1", uc.calls)
	}
}

func TestHandlerUnauthorized(t *testing.T) {
	t.Parallel()

	uc := &stubSyncUsecase{}
	h := New(uc, Config{Token: "secret"})
	req := httptest.NewRequest(http.MethodPost, "/internal/notion-sync", nil)
	rec := httptest.NewRecorder()
	e := echo.New()
	c := e.NewContext(req, rec)

	if err := h.Handle(c); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	if uc.calls != 0 {
		t.Fatalf("usecase calls = %d, want 0", uc.calls)
	}
}

func TestHandlerUnauthorizedVariants(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		auth string
	}{
		{name: "token without Bearer prefix", auth: "secret"},
		{name: "wrong token", auth: "Bearer wrong"},
		{name: "malformed header (no Bearer prefix)", auth: "foo bar"},
		{name: "lowercase scheme", auth: "bearer secret"},
		{name: "empty token after Bearer", auth: "Bearer "},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			uc := &stubSyncUsecase{}
			h := New(uc, Config{Token: "secret"})
			req := httptest.NewRequest(http.MethodPost, "/internal/notion-sync", nil)
			if tc.auth != "" {
				req.Header.Set("Authorization", tc.auth)
			}
			rec := httptest.NewRecorder()
			e := echo.New()
			c := e.NewContext(req, rec)

			if err := h.Handle(c); err != nil {
				t.Fatalf("Handle: %v", err)
			}
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", rec.Code)
			}
			if uc.calls != 0 {
				t.Fatalf("usecase calls = %d, want 0 (auth must reject before invoking usecase)", uc.calls)
			}
		})
	}
}

func TestHandlerSuccess(t *testing.T) {
	t.Parallel()

	uc := &stubSyncUsecase{out: usecase.MasterNotionSyncOutput{
		CardgroupID: "cg-1",
		Inserted:    2,
		Updated:     3,
		Deleted:     1,
	}}
	h := New(uc, Config{
		Token:               "secret",
		PageIDs:             []string{"p1", "p2"},
		MasterCardgroupName: "English",
	})
	req := httptest.NewRequest(http.MethodPost, "/internal/notion-sync", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	e := echo.New()
	c := e.NewContext(req, rec)

	if err := h.Handle(c); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if uc.calls != 1 {
		t.Fatalf("usecase calls = %d, want 1", uc.calls)
	}
	if uc.in.MasterCardgroupName != "English" || len(uc.in.PageIDs) != 2 {
		t.Fatalf("input = %+v", uc.in)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["cardgroupId"] != "cg-1" {
		t.Fatalf("cardgroupId = %v, want cg-1", body["cardgroupId"])
	}
	// Renaming these keys would silently break the scheduler runbook tooling.
	if body["inserted"] != float64(2) {
		t.Fatalf("inserted = %v, want 2", body["inserted"])
	}
	if body["updated"] != float64(3) {
		t.Fatalf("updated = %v, want 3", body["updated"])
	}
	if body["deleted"] != float64(1) {
		t.Fatalf("deleted = %v, want 1", body["deleted"])
	}
}

func TestHandlerSuccess_ParseErrorsJSONShape(t *testing.T) {
	t.Parallel()

	uc := &stubSyncUsecase{out: usecase.MasterNotionSyncOutput{
		CardgroupID: "cg-1",
		ParseErrors: []usecase.CardImportError{
			{Line: 2, Message: "duplicate front in Notion pages (later occurrence wins)", Front: "apple", Back: "fruit"},
			{Line: 3, Message: "syntax error: unexpected ..."},
		},
	}}
	h := New(uc, Config{Token: "secret"})
	req := httptest.NewRequest(http.MethodPost, "/internal/notion-sync", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	e := echo.New()
	c := e.NewContext(req, rec)

	if err := h.Handle(c); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	var body map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}

	rawErrs, ok := body["parseErrors"]
	if !ok {
		t.Fatal("parseErrors key missing from response body")
	}

	var parseErrors []map[string]any
	if err := json.Unmarshal(rawErrs, &parseErrors); err != nil {
		t.Fatalf("decode parseErrors: %v", err)
	}
	if len(parseErrors) != 2 {
		t.Fatalf("parseErrors len = %d, want 2", len(parseErrors))
	}

	e0 := parseErrors[0]
	if e0["line"] != float64(2) {
		t.Fatalf("parseErrors[0].line = %v, want 2", e0["line"])
	}
	if e0["message"] != "duplicate front in Notion pages (later occurrence wins)" {
		t.Fatalf("parseErrors[0].message = %v", e0["message"])
	}
	if e0["front"] != "apple" {
		t.Fatalf("parseErrors[0].front = %v, want apple", e0["front"])
	}
	if e0["back"] != "fruit" {
		t.Fatalf("parseErrors[0].back = %v, want fruit", e0["back"])
	}

	e1 := parseErrors[1]
	if e1["line"] != float64(3) {
		t.Fatalf("parseErrors[1].line = %v, want 3", e1["line"])
	}
	if _, ok := e1["front"]; ok {
		t.Fatal("parseErrors[1] must not have front key (omitempty), but it is present")
	}
	if _, ok := e1["back"]; ok {
		t.Fatal("parseErrors[1] must not have back key (omitempty), but it is present")
	}
}

func TestHandlerErrorMapping(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		err  error
		want int
	}{
		{name: "unclassified", err: errors.New("boom"), want: http.StatusInternalServerError},
		{name: "context cancelled", err: context.Canceled, want: http.StatusGatewayTimeout},
		{
			name: "fetch failure carrying retry exhaustion",
			err:  eris.Wrap(errors.Join(usecase.ErrNotionSyncFetch, eris.Wrap(notion.ErrRetryAttempts, "notion: retry request")), "fetch pages"),
			want: http.StatusGatewayTimeout,
		},
		{name: "fetch", err: errors.Join(usecase.ErrNotionSyncFetch, errors.New("boom")), want: http.StatusBadGateway},
		{name: "retry elapsed", err: errors.Join(notion.ErrRetryElapsed, errors.New("boom")), want: http.StatusGatewayTimeout},
		{name: "retry attempts", err: errors.Join(notion.ErrRetryAttempts, errors.New("boom")), want: http.StatusGatewayTimeout},
		{name: "context", err: context.DeadlineExceeded, want: http.StatusGatewayTimeout},
		{name: "invalid input", err: errors.Join(usecase.ErrNotionSyncInvalidInput, errors.New("boom")), want: http.StatusUnprocessableEntity},
		{name: "parse", err: errors.Join(usecase.ErrNotionSyncParse, errors.New("boom")), want: http.StatusUnprocessableEntity},
		{name: "cap exceeded", err: eris.Wrap(usecase.ErrNotionSyncInvalidInput, "parsed rows exceed cap"), want: http.StatusUnprocessableEntity},
		{name: "persist", err: errors.Join(usecase.ErrNotionSyncPersist, errors.New("boom")), want: http.StatusInternalServerError},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			uc := &stubSyncUsecase{err: tc.err}
			h := New(uc, Config{Token: "secret"})
			req := httptest.NewRequest(http.MethodPost, "/internal/notion-sync", strings.NewReader(""))
			req.Header.Set("Authorization", "Bearer secret")
			rec := httptest.NewRecorder()
			e := echo.New()
			c := e.NewContext(req, rec)

			if err := h.Handle(c); err != nil {
				t.Fatalf("Handle: %v", err)
			}
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}

// Tests calling this helper must run sequentially because it mutates global slog state.
func captureHandlerLogger(t *testing.T, buf *bytes.Buffer, uc SyncUsecase, cfg Config) *Handler {
	t.Helper()
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })
	slog.SetDefault(slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	return New(uc, cfg)
}

func decodeLogLinesNotionSync(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var records []map[string]any
	for line := range bytes.SplitSeq(bytes.TrimSpace(buf.Bytes()), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal(line, &rec); err != nil {
			t.Fatalf("decode log line %q: %v", line, err)
		}
		records = append(records, rec)
	}
	return records
}

func TestHandle_FetchError_AttachesErrorChain(t *testing.T) {
	var buf bytes.Buffer
	uc := &stubSyncUsecase{err: eris.Wrap(usecase.ErrNotionSyncFetch, "notion api: 503")}
	h := captureHandlerLogger(t, &buf, uc, Config{Token: "secret"})

	req := httptest.NewRequest(http.MethodPost, "/internal/notion-sync", strings.NewReader(""))
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	e := echo.New()
	c := e.NewContext(req, rec)

	if err := h.Handle(c); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", rec.Code)
	}

	records := decodeLogLinesNotionSync(t, &buf)
	if len(records) != 1 {
		t.Fatalf("expected 1 log line, got %d: %s", len(records), buf.String())
	}
	r := records[0]
	if r["level"] != "WARN" {
		t.Errorf("expected level=WARN, got %v", r["level"])
	}
	if _, hasChain := r["error_chain"]; !hasChain {
		t.Error("error_chain attribute must be present on WARN log for fetch failure")
	}
}

func TestHandle_PersistError_AttachesErrorChain(t *testing.T) {
	var buf bytes.Buffer
	uc := &stubSyncUsecase{err: eris.Wrap(usecase.ErrNotionSyncPersist, "db: connection refused")}
	h := captureHandlerLogger(t, &buf, uc, Config{Token: "secret"})

	req := httptest.NewRequest(http.MethodPost, "/internal/notion-sync", strings.NewReader(""))
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	e := echo.New()
	c := e.NewContext(req, rec)

	if err := h.Handle(c); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}

	records := decodeLogLinesNotionSync(t, &buf)
	if len(records) != 1 {
		t.Fatalf("expected 1 log line, got %d: %s", len(records), buf.String())
	}
	r := records[0]
	if r["level"] != "ERROR" {
		t.Errorf("expected level=ERROR, got %v", r["level"])
	}
	if r["msg"] != "notion sync: persist failed" {
		t.Errorf("unexpected msg: %v", r["msg"])
	}
	chain, ok := r["error_chain"].(map[string]any)
	if !ok {
		t.Fatalf("error_chain is not a JSON object: %T", r["error_chain"])
	}
	root, hasRoot := chain["root"].(map[string]any)
	if !hasRoot {
		t.Error("error_chain must have root entry (got external-only shape; stub may be using stdlib errors.New)")
	}
	if root != nil {
		if stack, _ := root["stack"].([]any); len(stack) == 0 {
			t.Error("error_chain.root.stack must contain at least one frame")
		}
	}
}

func TestHandlerSuccess_ResponseJSONGolden(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		out  usecase.MasterNotionSyncOutput
		want string
	}{
		{
			name: "all fields and kinds",
			out: usecase.MasterNotionSyncOutput{
				CardgroupID: "cg", Inserted: 1, Updated: 2, Deleted: 3,
				KeptPages: []usecase.NotionKeptPage{{PageID: "B", Reason: usecase.NotionKeptPageAllRowsRejected}},
				Parsed:    []usecase.ParsedRow{{Front: "question", Back: "answer", SourcePageID: "page", Line: 6}},
				ParseErrors: []usecase.CardImportError{
					{Line: 1, Message: "invalid", Kind: usecase.CardImportErrKindHard},
					{Line: 2, Message: "missing back", Kind: usecase.CardImportErrKindFrontOnly, Snippet: "q"},
					{Line: 3, Message: "missing front", Kind: usecase.CardImportErrKindBackOnly, Snippet: "a"},
					{Line: 4, Message: "unknown", Kind: usecase.CardImportErrKindUnrecognized},
					{Line: 5, Message: "repeat", Kind: usecase.CardImportErrKindDuplicate, Front: "f", Back: "b"},
				},
			},
			want: `{"cardgroupId":"cg","inserted":1,"updated":2,"deleted":3,"parsed":[{"front":"question","back":"answer","sourcePageId":"page","line":6}],"parseErrors":[` +
				`{"line":1,"message":"invalid","kind":"HARD"},` +
				`{"line":2,"message":"missing back","kind":"FRONT_ONLY","snippet":"q"},` +
				`{"line":3,"message":"missing front","kind":"BACK_ONLY","snippet":"a"},` +
				`{"line":4,"message":"unknown","kind":"UNRECOGNIZED"},` +
				`{"line":5,"message":"repeat","kind":"DUPLICATE","front":"f","back":"b"}],"keptPages":[{"pageId":"B","reason":"ALL_ROWS_REJECTED"}]}` + "\n",
		},
		{
			name: "nil slices",
			want: `{"cardgroupId":"","inserted":0,"updated":0,"deleted":0,"parsed":null,"parseErrors":null,"keptPages":null}` + "\n",
		},
		{
			name: "empty slices",
			out:  usecase.MasterNotionSyncOutput{Parsed: []usecase.ParsedRow{}, ParseErrors: []usecase.CardImportError{}, KeptPages: []usecase.NotionKeptPage{}},
			want: `{"cardgroupId":"","inserted":0,"updated":0,"deleted":0,"parsed":[],"parseErrors":[],"keptPages":[]}` + "\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := New(&stubSyncUsecase{out: tc.out}, Config{Token: "secret"})
			req := httptest.NewRequest(http.MethodPost, "/internal/notion-sync", nil)
			req.Header.Set("Authorization", "Bearer secret")
			rec := httptest.NewRecorder()
			if err := h.Handle(echo.New().NewContext(req, rec)); err != nil {
				t.Fatal(err)
			}
			if got := rec.Body.String(); got != tc.want {
				t.Fatalf("body = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNew_PanicsOnInvalidArguments(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		uc   SyncUsecase
		cfg  Config
	}{
		{name: "nil usecase", cfg: Config{Token: "secret"}},
		{name: "empty token", uc: &stubSyncUsecase{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Panics(t, func() { New(tc.uc, tc.cfg) })
		})
	}
}
