package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
	"github.com/rotisserie/eris"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"gorm.io/gorm"

	"backend/graph/resolver"
	"backend/internal/auth"
	"backend/internal/database"
	"backend/internal/database/testsupport"
	"backend/internal/domain"
	"backend/internal/domain/service"
	"backend/internal/handler/notionsync"
	"backend/internal/handler/ping"
	"backend/internal/logging"
	"backend/internal/repository"
	"backend/internal/telemetry"
	"backend/internal/usecase"
)

var testDBURL string

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	ctx := context.Background()
	container, err := tcpostgres.Run(ctx,
		"postgres:15-alpine",
		tcpostgres.WithDatabase("flamingo_test"),
		tcpostgres.WithUsername("test"),
		tcpostgres.WithPassword("test"),
		// BasicWaitStrategies matches the pattern used by database/repository
		// tests: the default wait is racy against postgres's init-time restart.
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "tcpostgres run: %v\n", err)
		return 1
	}
	defer func() {
		if err := testcontainers.TerminateContainer(container); err != nil {
			fmt.Fprintf(os.Stderr, "terminate container: %v\n", err)
		}
	}()

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintf(os.Stderr, "conn string: %v\n", err)
		return 1
	}
	if err := testsupport.BootstrapAuthSchema(ctx, dsn); err != nil {
		fmt.Fprintf(os.Stderr, "bootstrap: %v\n", err)
		return 1
	}
	if err := database.Migrate(dsn); err != nil {
		fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		return 1
	}
	testDBURL = dsn
	return m.Run()
}

func noopAuthMW(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error { return next(c) }
}

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(newRouter(resolver.NewResolver(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil), noopAuthMW, loaderDeps{}, ping.New(nil, "test-token"), nil, serverConfigFromEnv(slog.Default()).introspectionEnabled))
	t.Cleanup(ts.Close)
	return ts
}

func setNotionSyncEnv(t *testing.T) {
	t.Helper()
	t.Setenv("NOTION_TOKEN", "notion-test-token")
	t.Setenv("NOTION_PAGE_IDS", "page-1,page-2")
	t.Setenv("NOTION_MASTER_CARDGROUP_NAME", "English")
	t.Setenv("NOTION_SYNC_TOKEN", "sync-test-token")
}

// unsetNotionSyncEnv blanks all four NOTION_* vars so that run() treats
// notion-sync as disabled and skips registering /internal/notion-sync.
func unsetNotionSyncEnv(t *testing.T) {
	t.Helper()
	t.Setenv("NOTION_TOKEN", "")
	t.Setenv("NOTION_PAGE_IDS", "")
	t.Setenv("NOTION_MASTER_CARDGROUP_NAME", "")
	t.Setenv("NOTION_SYNC_TOKEN", "")
}

func getJSON(t *testing.T, url string) (int, map[string]string) {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}

	var payload map[string]string
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode JSON: %v (body=%q)", err, body)
	}
	return res.StatusCode, payload
}

func TestHealthEndpoint(t *testing.T) {
	t.Parallel()
	ts := newTestServer(t)

	status, body := getJSON(t, ts.URL+"/health")
	if status != http.StatusOK {
		t.Errorf("status = %d, want %d", status, http.StatusOK)
	}
	if got, want := body["status"], "ok"; got != want {
		t.Errorf("body[\"status\"] = %q, want %q", got, want)
	}
}

func TestHealthEndpoint_Head(t *testing.T) {
	t.Parallel()
	ts := newTestServer(t)

	res, err := http.Head(ts.URL + "/health")
	if err != nil {
		t.Fatalf("HEAD %s/health: %v", ts.URL, err)
	}
	defer res.Body.Close()

	// HEAD must succeed (not 405) so external uptime monitors that only issue
	// HEAD requests classify the service as up while still resetting Render's
	// free-tier idle timer.
	if res.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want %d", res.StatusCode, http.StatusOK)
	}

	// Per HTTP semantics net/http strips the body from a HEAD response.
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if len(body) != 0 {
		t.Errorf("HEAD response body = %q, want empty", body)
	}
}

func TestRootEndpoint(t *testing.T) {
	t.Parallel()
	ts := newTestServer(t)

	status, body := getJSON(t, ts.URL+"/")
	if status != http.StatusOK {
		t.Errorf("status = %d, want %d", status, http.StatusOK)
	}
	if got, want := body["service"], "flamingo-armond-backend"; got != want {
		t.Errorf("body[\"service\"] = %q, want %q", got, want)
	}
}

// TestBuildResolver_WiresResolverAndHandlers is a wiring smoke test: it asserts
// buildResolver returns a non-nil resolver and ping handler, and a nil notion
// sync handler when notion sync is disabled. It uses the testcontainer Postgres
// (testDBURL) opened the same way the other DB-backed tests in this file do.
func TestBuildResolver_WiresResolverAndHandlers(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	db, err := database.Open(ctx, database.Config{URL: testDBURL})
	if err != nil {
		t.Fatalf("db open: %v", err)
	}
	t.Cleanup(db.Close)

	repos := newAppRepos(db, slog.New(slog.DiscardHandler))
	authSvc := auth.NewService(repos.userRole)
	adminGate := usecase.NewAdminGate(authSvc)

	resolvers, pingHandler, notionSyncHandler, err := buildResolver(
		repos, authSvc, adminGate, slog.New(slog.DiscardHandler),
		notionsync.EnvConfig{}, true /* notionSyncDisabled */, "ping-token",
	)
	if err != nil {
		t.Fatalf("buildResolver returned error: %v", err)
	}
	if resolvers == nil {
		t.Fatal("expected non-nil resolver")
	}
	if pingHandler == nil {
		t.Fatal("expected non-nil ping handler")
	}
	if notionSyncHandler != nil {
		t.Fatal("notion sync disabled => nil handler")
	}
}

// TestBuildResolver_NotionEnabledRetryConfigError asserts that when notion sync
// is enabled, a malformed notion retry-config env var (NOTION_MAX_ATTEMPTS) makes
// buildResolver propagate notion.RetryConfigFromEnv's error and return a nil
// resolver. It reuses the same testcontainer Postgres harness as the wiring test.
func TestBuildResolver_NotionEnabledRetryConfigError(t *testing.T) {
	t.Setenv("NOTION_MAX_ATTEMPTS", "not-a-number")

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	db, err := database.Open(ctx, database.Config{URL: testDBURL})
	if err != nil {
		t.Fatalf("db open: %v", err)
	}
	t.Cleanup(db.Close)

	repos := newAppRepos(db, slog.New(slog.DiscardHandler))
	authSvc := auth.NewService(repos.userRole)
	adminGate := usecase.NewAdminGate(authSvc)

	resolvers, _, _, err := buildResolver(
		repos, authSvc, adminGate, slog.New(slog.DiscardHandler),
		notionsync.EnvConfig{}, false /* notionSyncDisabled */, "ping-token",
	)
	if err == nil {
		t.Fatal("expected error from invalid NOTION_MAX_ATTEMPTS, got nil")
	}
	if resolvers != nil {
		t.Fatal("expected nil resolver on error")
	}
}

// TestBuildNotionIntegration_RetryConfigError drives the extracted helper's only
// error path directly: a malformed NOTION_MAX_ATTEMPTS makes
// notion.RetryConfigFromEnv fail, so buildNotionIntegration must return that error
// unchanged and a nil sync handler. The error path returns before any DB-backed
// wiring, so no testcontainer Postgres is needed.
func TestBuildNotionIntegration_RetryConfigError(t *testing.T) {
	t.Setenv("NOTION_MAX_ATTEMPTS", "not-a-number")

	handler, err := buildNotionIntegration(
		&appRepos{}, notionsync.EnvConfig{}, slog.New(slog.DiscardHandler),
	)
	if err == nil {
		t.Fatal("expected error from invalid NOTION_MAX_ATTEMPTS, got nil")
	}
	if handler != nil {
		t.Errorf("expected nil notion sync handler on error, got %v", handler)
	}
}

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	_, port, err := net.SplitHostPort(l.Addr().String())
	_ = l.Close()
	if err != nil {
		t.Fatalf("split host/port: %v", err)
	}
	return port
}

func waitHealthy(t *testing.T, port string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	url := "http://127.0.0.1:" + port + "/health"
	for time.Now().Before(deadline) {
		res, err := http.Get(url)
		if err == nil {
			_ = res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("server at %s did not become healthy within %s", url, timeout)
}

func TestRunGracefulShutdown(t *testing.T) {
	tsJWKS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"keys": []}`))
	}))
	defer tsJWKS.Close()

	t.Setenv("SUPABASE_JWKS_URL", tsJWKS.URL)
	t.Setenv("SUPABASE_JWT_AUDIENCE", "authenticated")
	t.Setenv("SUPABASE_JWT_ISSUER", "http://issuer.test")
	t.Setenv("SUPABASE_DB_URL", testDBURL)
	t.Setenv("PING_TOKEN", "test-token")
	setNotionSyncEnv(t)

	port := freePort(t)
	t.Setenv("PORT", port)
	t.Setenv("SHUTDOWN_TIMEOUT", "2s")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- run(ctx, slog.New(slog.DiscardHandler))
	}()

	waitHealthy(t, port, 3*time.Second)

	cancel()

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("run returned error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run did not return within timeout after context cancel")
	}
}

// TestRun_NotionSyncDisabledWhenEnvMissing verifies that when all five
// NOTION_* env vars are absent, run() starts successfully and the router does
// not register /internal/notion-sync (the nil-guard in newRouter skips it).
// A POST to that path must return 404.
func TestRun_NotionSyncDisabledWhenEnvMissing(t *testing.T) {
	tsJWKS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"keys": []}`))
	}))
	defer tsJWKS.Close()

	t.Setenv("SUPABASE_JWKS_URL", tsJWKS.URL)
	t.Setenv("SUPABASE_JWT_AUDIENCE", "authenticated")
	t.Setenv("SUPABASE_JWT_ISSUER", "http://issuer.test")
	t.Setenv("SUPABASE_DB_URL", testDBURL)
	t.Setenv("PING_TOKEN", "test-token")
	unsetNotionSyncEnv(t)

	port := freePort(t)
	t.Setenv("PORT", port)
	t.Setenv("SHUTDOWN_TIMEOUT", "2s")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- run(ctx, slog.New(slog.DiscardHandler))
	}()

	waitHealthy(t, port, 3*time.Second)

	// /internal/notion-sync must be absent from the router when the handler is nil.
	res, err := http.Post("http://127.0.0.1:"+port+"/internal/notion-sync", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /internal/notion-sync: %v", err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want %d (notion-sync route should be unregistered)", res.StatusCode, http.StatusNotFound)
	}

	cancel()

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("run returned error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run did not return within timeout after context cancel")
	}
}

// TestRun_WarnsAtBootWhenNoAdminExists pins the warnIfNoAdmin call inside
// run(). The helper returns nothing, so deleting the call still compiles and
// the helper's own unit tests stay green; only run()'s log output notices.
func TestRun_WarnsAtBootWhenNoAdminExists(t *testing.T) {
	db, err := database.Open(t.Context(), database.Config{URL: testDBURL})
	if err != nil {
		t.Fatalf("db open: %v", err)
	}
	adminCount, err := repository.NewUserRoleRepository(db.GORM).CountAdmins(t.Context())
	db.Close()
	if err != nil {
		t.Fatalf("CountAdmins: %v", err)
	}
	if adminCount != 0 {
		t.Skipf("pre-condition: %d admin role-holder(s) already exist; the boot WARN would not fire", adminCount)
	}

	tsJWKS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"keys": []}`))
	}))
	defer tsJWKS.Close()

	t.Setenv("SUPABASE_JWKS_URL", tsJWKS.URL)
	t.Setenv("SUPABASE_JWT_AUDIENCE", "authenticated")
	t.Setenv("SUPABASE_JWT_ISSUER", "http://issuer.test")
	t.Setenv("SUPABASE_DB_URL", testDBURL)
	t.Setenv("PING_TOKEN", "test-token")
	unsetNotionSyncEnv(t)

	port := freePort(t)
	t.Setenv("PORT", port)
	t.Setenv("SHUTDOWN_TIMEOUT", "2s")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn}))

	errCh := make(chan error, 1)
	go func() {
		errCh <- run(ctx, logger)
	}()

	waitHealthy(t, port, 3*time.Second)
	cancel()

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("run returned error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run did not return within timeout after context cancel")
	}

	const wantMsg = "admin bootstrap: no admin role-holder exists"
	for _, rec := range decodeLogRecords(t, &buf) {
		if rec["msg"] == wantMsg {
			return
		}
	}
	t.Fatalf("run() did not log %q at boot; output: %s", wantMsg, buf.String())
}

func TestRun_FailsWhenJWKSURLMissing(t *testing.T) {
	t.Setenv("SUPABASE_JWKS_URL", "")
	t.Setenv("SUPABASE_JWT_AUDIENCE", "authenticated")
	t.Setenv("SUPABASE_JWT_ISSUER", "http://issuer.test")
	t.Setenv("SUPABASE_DB_URL", testDBURL)
	t.Setenv("PING_TOKEN", "test-token")

	err := run(context.Background(), slog.New(slog.DiscardHandler))
	if err == nil {
		t.Fatal("expected run to fail when SUPABASE_JWKS_URL is empty")
	}
	if !strings.Contains(err.Error(), "SUPABASE_JWKS_URL") && !strings.Contains(err.Error(), "JWKS") {
		t.Fatalf("expected error to mention JWKS or SUPABASE_JWKS_URL, got: %v", err)
	}
}

func TestRun_FailsWhenDBURLMissing(t *testing.T) {
	tsJWKS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"keys": []}`))
	}))
	defer tsJWKS.Close()

	t.Setenv("SUPABASE_JWKS_URL", tsJWKS.URL)
	t.Setenv("SUPABASE_JWT_AUDIENCE", "authenticated")
	t.Setenv("SUPABASE_JWT_ISSUER", "http://issuer.test")
	t.Setenv("SUPABASE_DB_URL", "")
	t.Setenv("PING_TOKEN", "test-token")

	err := run(context.Background(), slog.New(slog.DiscardHandler))
	if err == nil {
		t.Fatal("expected error when SUPABASE_DB_URL is empty, got nil")
	}
	if !strings.Contains(err.Error(), "SUPABASE_DB_URL") {
		t.Fatalf("expected error to mention SUPABASE_DB_URL, got: %v", err)
	}
}

func TestRun_FailsWhenPINGTokenMissing(t *testing.T) {
	tsJWKS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"keys": []}`))
	}))
	defer tsJWKS.Close()

	t.Setenv("SUPABASE_JWKS_URL", tsJWKS.URL)
	t.Setenv("SUPABASE_JWT_AUDIENCE", "authenticated")
	t.Setenv("SUPABASE_JWT_ISSUER", "http://issuer.test")
	t.Setenv("SUPABASE_DB_URL", testDBURL)
	t.Setenv("PING_TOKEN", "")

	err := run(context.Background(), slog.New(slog.DiscardHandler))
	if err == nil {
		t.Fatal("expected error when PING_TOKEN is empty, got nil")
	}
	if !strings.Contains(err.Error(), "PING_TOKEN") {
		t.Fatalf("expected error to mention PING_TOKEN, got: %v", err)
	}
}

func TestGraphQLHealth(t *testing.T) {
	t.Parallel()
	ts := newTestServer(t)

	body := bytes.NewBufferString(`{"query":"{ health }"}`)
	res, err := http.Post(ts.URL+"/query", "application/json", body)
	if err != nil {
		t.Fatalf("POST /query: %v", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}

	var payload struct {
		Data struct {
			Health string `json:"health"`
		} `json:"data"`
		Errors []any `json:"errors"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(payload.Errors) != 0 {
		t.Fatalf("errors = %+v, want none", payload.Errors)
	}
	if payload.Data.Health != "ok" {
		t.Fatalf("data.health = %q, want %q", payload.Data.Health, "ok")
	}
}

// TestQueryEndpoint_RejectsOversizedBody asserts that a POST to /query whose
// body exceeds the body-size cap is rejected with 413 before gqlgen buffers it
// into memory. Without the middleware.BodyLimit guard in newRouter, gqlgen's
// transport.POST reads the whole body and this request would not return 413.
// The /query group uses noopAuthMW, so this vector is reachable unauthenticated.
func TestQueryEndpoint_RejectsOversizedBody(t *testing.T) {
	t.Parallel()
	ts := newTestServer(t)

	// One byte over the cap. Content is irrelevant: BodyLimit rejects on the
	// Content-Length header before the GraphQL transport reads the body.
	oversized := bytes.Repeat([]byte("a"), int(queryBodyLimitBytes)+1)
	res, err := http.Post(ts.URL+"/query", "application/json", bytes.NewReader(oversized))
	if err != nil {
		t.Fatalf("POST /query: %v", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", res.StatusCode, http.StatusRequestEntityTooLarge)
	}
}

// TestQueryEndpoint_AcceptsLargePayloadUnderCap asserts that a legitimately
// large request — bigger than the 1 MiB card-import cap but under the 2 MiB
// body limit — still passes the BodyLimit guard and executes normally. The
// query is padded to ~1.5 MiB with a trailing GraphQL comment, which the lexer
// ignores, so { health } resolves to "ok".
func TestQueryEndpoint_AcceptsLargePayloadUnderCap(t *testing.T) {
	t.Parallel()
	ts := newTestServer(t)

	// 1.5 MiB of comment padding: comfortably above the 1 MiB card-import cap,
	// comfortably below the 2 MiB body limit.
	padding := strings.Repeat("a", 1536*1024)
	query := "{ health }\n#" + padding
	reqBody, err := json.Marshal(map[string]string{"query": query})
	if err != nil {
		t.Fatalf("marshal query: %v", err)
	}
	if len(reqBody) <= 1024*1024 || len(reqBody) >= int(queryBodyLimitBytes) {
		t.Fatalf("test body size %d not between 1 MiB and the 2 MiB cap", len(reqBody))
	}

	res, err := http.Post(ts.URL+"/query", "application/json", bytes.NewReader(reqBody))
	if err != nil {
		t.Fatalf("POST /query: %v", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (large-but-under-cap payload must not be rejected)", res.StatusCode)
	}

	var payload struct {
		Data struct {
			Health string `json:"health"`
		} `json:"data"`
		Errors []any `json:"errors"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(payload.Errors) != 0 {
		t.Fatalf("errors = %+v, want none", payload.Errors)
	}
	if payload.Data.Health != "ok" {
		t.Fatalf("data.health = %q, want %q", payload.Data.Health, "ok")
	}
}

// jwtFixture bundles an ECDSA signing key plus a JWKS endpoint that exposes its
// public key, so integration tests can mint Supabase-shaped JWTs that the real
// auth.AuthMiddleware will accept.
type jwtFixture struct {
	priv     *ecdsa.PrivateKey
	kid      string
	jwksURL  string
	audience string
	issuer   string
}

func newJWTFixture(t *testing.T) *jwtFixture {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate ecdsa key: %v", err)
	}
	kid := "test-kid"
	// Build a JWKS entry for the test JWKS endpoint. The handler below serves
	// these as JSON Web Keys per RFC 7517/7518: an "EC" key on curve "P-256"
	// is described by the base64url-encoded x and y coordinates of its public
	// point (RFC 7518 §6.2.1).
	//
	// Go 1.26 deprecated direct access to ecdsa.PublicKey.X / Y because:
	//   1. *big.Int handles are mutable — callers could overwrite the raw
	//      coordinates and produce an invalid key.
	//   2. *big.Int operations are not constant-time, so reading the
	//      coordinates with .Bytes() leaks timing information on shared
	//      buffers.
	//
	// (*ecdsa.PublicKey).Bytes (added in Go 1.25) returns the SEC1
	// uncompressed encoding:
	//
	//   pub = 0x04 || X (32 bytes, big-endian) || Y (32 bytes, big-endian)
	//
	// For P-256 that is exactly 65 bytes, so pub[1:33] is X and pub[33:] is Y.
	// Unlike (*big.Int).Bytes(), .Bytes() always pads to the curve byte length
	// (32 for P-256), which is what JWKS requires — the previous code path
	// could emit a 31-byte coordinate when X or Y happened to have a leading
	// zero, yielding a JWKS entry that some parsers reject.
	pub, err := priv.PublicKey.Bytes()
	if err != nil {
		t.Fatalf("public key bytes: %v", err)
	}
	xB64 := base64.RawURLEncoding.EncodeToString(pub[1:33])
	yB64 := base64.RawURLEncoding.EncodeToString(pub[33:])
	jwks := map[string]any{"keys": []map[string]any{{
		"kty": "EC", "crv": "P-256", "alg": "ES256",
		"kid": kid, "x": xB64, "y": yB64, "use": "sig",
	}}}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jwks)
	}))
	t.Cleanup(ts.Close)
	return &jwtFixture{
		priv: priv, kid: kid, jwksURL: ts.URL,
		audience: "authenticated", issuer: "http://issuer.test",
	}
}

func (f *jwtFixture) sign(t *testing.T, sub string) string {
	t.Helper()
	claims := jwt.MapClaims{
		"sub": sub,
		"aud": f.audience,
		"iss": f.issuer,
		"exp": time.Now().Add(time.Hour).Unix(),
		"iat": time.Now().Unix(),
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	tok.Header["kid"] = f.kid
	signed, err := tok.SignedString(f.priv)
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	return signed
}

// insertAuthUser inserts a row into auth.users so the handle_new_user trigger
// creates the matching public.users row. Returns the generated user id.
func insertAuthUser(t *testing.T, ctx context.Context) string {
	t.Helper()
	pool, err := pgxpool.New(ctx, testDBURL)
	if err != nil {
		t.Fatalf("pgxpool new: %v", err)
	}
	defer pool.Close()

	id := uuid.NewString()
	email := "user-" + id[:8] + "@test"
	if _, err := pool.Exec(ctx, `INSERT INTO auth.users(id, email) VALUES ($1, $2)`, id, email); err != nil {
		t.Fatalf("insert auth.users: %v", err)
	}

	var count int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM public.users WHERE id = $1`, id).Scan(&count); err != nil {
		t.Fatalf("verify user row: %v", err)
	}
	if count == 0 {
		t.Fatalf("handle_new_user trigger did not create user for %s", id)
	}
	return id
}

// postGraphQL sends a GraphQL POST and decodes the envelope.
func postGraphQL(t *testing.T, url, body, bearer string) map[string]any {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode body (status=%d): %v body=%q", res.StatusCode, err, raw)
	}
	return out
}

func TestGraphQL_Me_Authenticated(t *testing.T) {
	f := newJWTFixture(t)
	ts, _ := newGraphQLTestServer(t, f)

	userID := insertAuthUser(t, context.Background())
	tok := f.sign(t, userID)

	resp := postGraphQL(t, ts.URL+"/query",
		`{"query":"{ me { id displayName bio avatarUrl } }"}`, tok)

	if errs, ok := resp["errors"].([]any); ok && len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	data, _ := resp["data"].(map[string]any)
	me, _ := data["me"].(map[string]any)
	if me == nil {
		t.Fatalf("expected data.me, got nil; resp=%v", resp)
	}
	if me["id"] != userID {
		t.Fatalf("expected me.id=%q, got %v", userID, me["id"])
	}
}

func TestGraphQL_UpdateProfile_Authenticated(t *testing.T) {
	f := newJWTFixture(t)
	ts, _ := newGraphQLTestServer(t, f)

	userID := insertAuthUser(t, context.Background())
	tok := f.sign(t, userID)

	mutation := `{"query":"mutation { updateProfile(input: { displayName: \"Alice\", bio: \"hi\" }) { __typename ... on UpdateProfileSuccess { user { id displayName bio } } ... on InputValidationError { field message } } }"}`
	resp := postGraphQL(t, ts.URL+"/query", mutation, tok)

	if errs, ok := resp["errors"].([]any); ok && len(errs) > 0 {
		t.Fatalf("unexpected errors on mutation: %v", errs)
	}
	data, _ := resp["data"].(map[string]any)
	upd, _ := data["updateProfile"].(map[string]any)
	if upd["__typename"] != "UpdateProfileSuccess" {
		t.Fatalf("expected UpdateProfileSuccess, got %v; resp=%v", upd["__typename"], resp)
	}
	user, _ := upd["user"].(map[string]any)
	if user == nil {
		t.Fatalf("expected updateProfile.user, got nil; resp=%v", resp)
	}
	if user["id"] != userID {
		t.Fatalf("expected user.id=%q, got %v", userID, user["id"])
	}
	if user["displayName"] != "Alice" {
		t.Fatalf("expected displayName=Alice, got %v", user["displayName"])
	}
	if user["bio"] != "hi" {
		t.Fatalf("expected bio=hi, got %v", user["bio"])
	}

	// Re-query me to verify persistence.
	meResp := postGraphQL(t, ts.URL+"/query",
		`{"query":"{ me { id displayName bio } }"}`, tok)
	if errs, ok := meResp["errors"].([]any); ok && len(errs) > 0 {
		t.Fatalf("unexpected errors on me re-query: %v", errs)
	}
	meData, _ := meResp["data"].(map[string]any)
	me, _ := meData["me"].(map[string]any)
	if me == nil {
		t.Fatalf("expected data.me on re-query, got nil; resp=%v", meResp)
	}
	if me["displayName"] != "Alice" {
		t.Fatalf("expected persisted displayName=Alice, got %v", me["displayName"])
	}
	if me["bio"] != "hi" {
		t.Fatalf("expected persisted bio=hi, got %v", me["bio"])
	}
}

// build101ComplexityQuery returns a GraphQL query body whose complexity exceeds
// 100. Each alias of "me { id displayName bio avatarUrl }" costs 5 points
// (1 for me + 4 scalar fields). 21 aliases = 105 points > limit of 100.
func build101ComplexityQuery() string {
	var sb strings.Builder
	sb.WriteString(`{"query":"query {`)
	for i := 1; i <= 21; i++ {
		fmt.Fprintf(&sb, " a%d: me { id displayName bio avatarUrl }", i)
	}
	sb.WriteString(` }"}`)
	return sb.String()
}

// postRaw POSTs body to url and returns the raw response bytes.
func postRaw(t *testing.T, url, body string) []byte {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return raw
}

func TestComplexityLimit_Rejects(t *testing.T) {
	ts := newTestServer(t)

	raw := postRaw(t, ts.URL+"/query", build101ComplexityQuery())

	var payload struct {
		Errors []struct {
			Message    string         `json:"message"`
			Extensions map[string]any `json:"extensions"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("decode body: %v (body=%q)", err, raw)
	}
	if len(payload.Errors) == 0 {
		t.Fatalf("expected complexity errors, got none; body=%q", raw)
	}
	code, _ := payload.Errors[0].Extensions["code"].(string)
	msg := payload.Errors[0].Message
	if code != "COMPLEXITY_LIMIT_EXCEEDED" && !strings.Contains(strings.ToLower(msg), "complexity") {
		t.Fatalf("expected complexity error, got code=%q message=%q", code, msg)
	}
}

func TestIntrospection_GatedByEnv(t *testing.T) {
	for _, tc := range []struct {
		value   string
		enabled bool
	}{
		{"", false}, {"off", false}, {"true", false}, {"on", true},
	} {
		t.Run("env="+tc.value, func(t *testing.T) {
			t.Setenv("GRAPHQL_INTROSPECTION", tc.value)
			ts := newTestServer(t)
			resp := postGraphQL(t, ts.URL+"/query", `{"query":"{ __schema { queryType { name } } }"}`, "")
			status := getStatus(t, ts.URL+"/playground")
			if tc.enabled {
				require.Equal(t, http.StatusOK, status)
				require.Empty(t, resp["errors"])
				require.Equal(t, map[string]any{
					"__schema": map[string]any{"queryType": map[string]any{"name": "Query"}},
				}, resp["data"])
			} else {
				require.Equal(t, http.StatusNotFound, status)
				errs, _ := resp["errors"].([]any)
				require.NotEmpty(t, errs, "%v", resp)
				require.Contains(t, strings.ToLower(errs[0].(map[string]any)["message"].(string)), "introspection")
			}
		})
	}
}

// getStatus issues a GET and returns only the HTTP status code. Used for
// routes whose body is not JSON (the Playground UI serves HTML).
func getStatus(t *testing.T, url string) int {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer res.Body.Close()
	return res.StatusCode
}

// installInMemoryTracer wires a fresh in-memory exporter as the global
// TracerProvider so individual tests can inspect emitted spans.
// The returned flush function must be called before reading spans.
func installInMemoryTracer(t *testing.T) (*tracetest.InMemoryExporter, func()) {
	t.Helper()
	exp := tracetest.NewInMemoryExporter()
	shutdown, err := telemetry.InitWithExporter(
		context.Background(),
		slog.New(slog.DiscardHandler),
		exp,
	)
	if err != nil {
		t.Fatalf("InitWithExporter: %v", err)
	}
	t.Cleanup(func() { _ = shutdown(context.Background()) })

	flush := func() {
		tp, ok := otel.GetTracerProvider().(interface {
			ForceFlush(context.Context) error
		})
		if ok {
			_ = tp.ForceFlush(context.Background())
		}
	}
	return exp, flush
}

func TestGraphQL_Me_EmitsSpans(t *testing.T) {
	exp, flush := installInMemoryTracer(t)

	f := newJWTFixture(t)
	ts, _ := newGraphQLTestServer(t, f)

	userID := insertAuthUser(t, context.Background())
	tok := f.sign(t, userID)

	resp := postGraphQL(t, ts.URL+"/query",
		`{"query":"query Me { me { id displayName bio avatarUrl } }"}`, tok)
	if errs, ok := resp["errors"].([]any); ok && len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}

	flush()

	spans := exp.GetSpans()
	names := make([]string, 0, len(spans))
	for _, s := range spans {
		names = append(names, s.Name)
	}
	t.Logf("emitted span names: %v", names)
	if len(spans) < 2 {
		t.Fatalf("expected >=2 spans (operation + resolver), got %d: names=%v", len(spans), names)
	}
	// otelgqlgen v0.17 emits the operation span as the operation name (e.g. "Me").
	// Accept either the bare operation name or the "query Me" form so the test
	// survives a future library bump.
	var sawOperation bool
	for _, n := range names {
		if n == "Me" || n == "query Me" || strings.Contains(n, "Me") {
			sawOperation = true
			break
		}
	}
	if !sawOperation {
		t.Errorf("expected an operation span referencing 'Me', got names=%v", names)
	}

	sawField := false
	for _, name := range names {
		if strings.HasPrefix(name, "User/") {
			sawField = true
			break
		}
	}
	if !sawField {
		t.Errorf("expected at least one User/<field> field-level span, got: %v", names)
	}
}

func TestGraphQL_APQ_HashOnly_Roundtrip(t *testing.T) {
	f := newJWTFixture(t)
	ts, _ := newGraphQLTestServer(t, f)

	userID := insertAuthUser(t, context.Background())
	tok := f.sign(t, userID)

	const query = `query Me { me { id displayName } }`
	hash := sha256Hex(query)

	// 1st POST: full query + hash to populate the APQ cache.
	firstBody := fmt.Sprintf(
		`{"query":%q,"extensions":{"persistedQuery":{"version":1,"sha256Hash":%q}}}`,
		query, hash,
	)
	resp1 := postGraphQL(t, ts.URL+"/query", firstBody, tok)
	if errs, ok := resp1["errors"].([]any); ok && len(errs) > 0 {
		t.Fatalf("1st request unexpected errors: %v", errs)
	}
	data1, _ := resp1["data"].(map[string]any)
	if data1["me"] == nil {
		t.Fatalf("1st request: expected data.me, resp=%v", resp1)
	}

	// 2nd POST: hash-only (no `query` field). Should resolve from APQ cache.
	secondBody := fmt.Sprintf(
		`{"extensions":{"persistedQuery":{"version":1,"sha256Hash":%q}}}`,
		hash,
	)
	resp2 := postGraphQL(t, ts.URL+"/query", secondBody, tok)
	if errs, ok := resp2["errors"].([]any); ok && len(errs) > 0 {
		raw, _ := json.Marshal(errs)
		if strings.Contains(string(raw), "PERSISTED_QUERY_NOT_FOUND") {
			t.Fatalf("2nd request returned PERSISTED_QUERY_NOT_FOUND, APQ not working: %s", raw)
		}
		t.Fatalf("2nd request unexpected errors: %v", errs)
	}
	data2, _ := resp2["data"].(map[string]any)
	if data2["me"] == nil {
		t.Fatalf("2nd request: expected data.me, resp=%v", resp2)
	}
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// TestGraphQL_PropagatesTraceparent verifies that an incoming W3C traceparent
// header is extracted by the otelhttp layer and that all emitted spans share
// the trace ID supplied by the caller.
func TestGraphQL_PropagatesTraceparent(t *testing.T) {
	exp, flush := installInMemoryTracer(t)

	// The /query group uses noopAuthMW so no real JWT is needed here.
	ts := newTestServer(t)

	const (
		traceIDHex  = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		spanIDHex   = "bbbbbbbbbbbbbbbb"
		traceparent = "00-" + traceIDHex + "-" + spanIDHex + "-01"
	)

	body := bytes.NewBufferString(`{"query":"{ health }"}`)
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/query", body)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("traceparent", traceparent)

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /query: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(res.Body)
		t.Fatalf("status = %d, body = %q", res.StatusCode, raw)
	}

	flush()

	spans := exp.GetSpans()
	if len(spans) == 0 {
		t.Fatal("expected at least one span, got none")
	}

	wantTraceID, err := hex.DecodeString(traceIDHex)
	if err != nil {
		t.Fatalf("decode traceIDHex: %v", err)
	}
	var wantArr [16]byte
	copy(wantArr[:], wantTraceID)

	names := make([]string, 0, len(spans))
	for _, s := range spans {
		names = append(names, s.Name)
		if s.SpanContext.TraceID() != wantArr {
			t.Errorf("span %q: TraceID = %s, want %s",
				s.Name, s.SpanContext.TraceID(), traceIDHex)
		}
	}
	t.Logf("propagation test span names: %v", names)

	var sawHTTP bool
	for _, n := range names {
		if strings.Contains(n, "/query") || strings.Contains(n, "POST") || strings.Contains(n, "graphql.http") {
			sawHTTP = true
			break
		}
	}
	if !sawHTTP {
		t.Errorf("expected an HTTP-layer span (POST /query or graphql.http), got: %v", names)
	}

	var sawOperation bool
	for _, n := range names {
		if strings.Contains(n, "Health") || strings.Contains(n, "health") || strings.Contains(n, "Query") {
			sawOperation = true
			break
		}
	}
	if !sawOperation {
		t.Errorf("expected a gqlgen operation or resolver span, got: %v", names)
	}

	// Verify the parent-child relationship: at least one server-side span must
	// have its Parent pointing at the injected (remote) span. This catches the
	// regression where otelhttp ignores the inbound traceparent and silently
	// creates a new root span — the spans would all share a *new* trace ID
	// instead of rooting back to the caller's spanIDHex.
	var sawInjectedParent bool
	for _, s := range spans {
		if s.Parent.SpanID().String() == spanIDHex &&
			s.Parent.TraceID().String() == traceIDHex {
			sawInjectedParent = true
			t.Logf("span %q correctly links to injected parent %s/%s",
				s.Name, traceIDHex, spanIDHex)
			break
		}
	}
	if !sawInjectedParent {
		t.Errorf("no span had Parent.SpanID=%q / Parent.TraceID=%q; "+
			"otelhttp may not be extracting the inbound traceparent. spans: %v",
			spanIDHex, traceIDHex, names)
	}
}

// TestLoader_Middleware_DoesNotBreakQuery selects me.lastSignInAt so the
// request resolves LastSignInByUserID through the real router's
// loader.Middleware, pinning that the router forwards its user repository.
func TestLoader_Middleware_DoesNotBreakQuery(t *testing.T) {
	f := newJWTFixture(t)
	ts, _ := newGraphQLTestServer(t, f)

	userID := insertAuthUser(t, context.Background())
	tok := f.sign(t, userID)

	resp := postGraphQL(t, ts.URL+"/query", `{"query":"{ me { id lastSignInAt } }"}`, tok)

	if errs, ok := resp["errors"].([]any); ok && len(errs) > 0 {
		t.Fatalf("unexpected errors (loader middleware may have broken request): %v", errs)
	}
	data, _ := resp["data"].(map[string]any)
	me, _ := data["me"].(map[string]any)
	if me == nil {
		t.Fatalf("expected data.me, got nil; resp=%v", resp)
	}
	if me["id"] != userID {
		t.Fatalf("expected me.id=%q, got %v", userID, me["id"])
	}
	if _, ok := me["lastSignInAt"]; !ok {
		t.Fatalf("expected data.me.lastSignInAt key (null is fine), got %v", me)
	}
}

// createTestCardgroup calls the createCardgroup mutation and returns the new cardgroup id.
// It serialises the full JSON body via json.Marshal so name is always a valid JSON string.
// Uses the CreateCardgroupResult union selection set; validates __typename before extracting the id.
func createTestCardgroup(t *testing.T, srvURL, bearer, name string) string {
	t.Helper()
	gqlQuery := fmt.Sprintf(`mutation { createCardgroup(input: {name: %s}) { __typename ... on CreateCardgroupSuccess { cardgroup { id name } } ... on InputValidationError { field message } } }`, gqlStringLit(name))
	body, err := json.Marshal(map[string]string{"query": gqlQuery})
	if err != nil {
		t.Fatalf("json.Marshal body: %v", err)
	}
	resp := postGraphQL(t, srvURL+"/query", string(body), bearer)
	if errs, ok := resp["errors"].([]any); ok && len(errs) > 0 {
		t.Fatalf("createCardgroup errors: %v", errs)
	}
	data, _ := resp["data"].(map[string]any)
	payload, _ := data["createCardgroup"].(map[string]any)
	if payload == nil {
		t.Fatalf("createCardgroup: expected payload, got nil; resp=%v", resp)
	}
	if payload["__typename"] != "CreateCardgroupSuccess" {
		t.Fatalf("createCardgroup: expected CreateCardgroupSuccess, got %v; resp=%v", payload["__typename"], resp)
	}
	cg, _ := payload["cardgroup"].(map[string]any)
	if cg == nil {
		t.Fatalf("createCardgroup: expected cardgroup, got nil; resp=%v", resp)
	}
	id, _ := cg["id"].(string)
	if id == "" {
		t.Fatalf("createCardgroup: empty id; resp=%v", resp)
	}
	return id
}

func createTestCard(t *testing.T, srvURL, bearer, cardgroupID, front, back string) string {
	t.Helper()
	// createCard now returns the CreateCardResult union: CreateCardSuccess on
	// the happy path, CardDuplicateFrontError when (cardgroup_id, front)
	// collides. The selection set discriminates via __typename so this helper
	// can assert success and surface the duplicate-front payload as a test failure.
	gqlQuery := fmt.Sprintf(`mutation {
		createCard(input: {cardgroupId: %s, front: %s, back: %s}) {
			__typename
			... on CreateCardSuccess {
				card { id front back cardgroupId }
			}
			... on CardDuplicateFrontError {
				message
				existingCardId
				existingBack
			}
		}
	}`, gqlStringLit(cardgroupID), gqlStringLit(front), gqlStringLit(back))
	body, err := json.Marshal(map[string]string{"query": gqlQuery})
	if err != nil {
		t.Fatalf("json.Marshal body: %v", err)
	}
	resp := postGraphQL(t, srvURL+"/query", string(body), bearer)
	if errs, ok := resp["errors"].([]any); ok && len(errs) > 0 {
		t.Fatalf("createCard errors: %v", errs)
	}
	data, _ := resp["data"].(map[string]any)
	payload, _ := data["createCard"].(map[string]any)
	if typename, _ := payload["__typename"].(string); typename != "CreateCardSuccess" {
		t.Fatalf("createCard: expected CreateCardSuccess, got %q; resp=%v", typename, resp)
	}
	card, _ := payload["card"].(map[string]any)
	if card == nil {
		t.Fatalf("createCard: expected card, got nil; resp=%v", resp)
	}
	id, _ := card["id"].(string)
	if id == "" {
		t.Fatalf("createCard: empty id; resp=%v", resp)
	}
	if card["cardgroupId"] != cardgroupID {
		t.Fatalf("createCard cardgroupId=%v, want %q", card["cardgroupId"], cardgroupID)
	}
	if card["front"] != front || card["back"] != back {
		t.Fatalf("createCard text mismatch: %v", card)
	}
	return id
}

// gqlStringLit returns s as a GraphQL string literal (double-quoted, with internal
// double-quotes and backslashes escaped). UUIDs and plain ASCII names are returned as-is.
func gqlStringLit(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

func TestGraphQL_CreateCardgroup_Then_MyCardgroupsConnection(t *testing.T) {
	f := newJWTFixture(t)
	ts, _ := newGraphQLTestServer(t, f)
	ctx := context.Background()
	sub := insertAuthUser(t, ctx)
	tok := f.sign(t, sub)

	cgID := createTestCardgroup(t, ts.URL, tok, "Vocab 1")

	resp := postGraphQL(t, ts.URL+"/query", `{"query":"{ myCardgroupsConnection(first: 100) { edges { node { id name } } totalCount } }"}`, tok)
	if errs, ok := resp["errors"].([]any); ok && len(errs) > 0 {
		t.Fatalf("myCardgroupsConnection errors: %v", errs)
	}
	data, _ := resp["data"].(map[string]any)
	conn, _ := data["myCardgroupsConnection"].(map[string]any)
	edges, _ := conn["edges"].([]any)
	if len(edges) != 1 {
		t.Fatalf("expected 1 cardgroup, got %d; resp=%v", len(edges), resp)
	}
	cg, _ := edges[0].(map[string]any)["node"].(map[string]any)
	if cg["id"] != cgID {
		t.Fatalf("expected id=%q, got %v", cgID, cg["id"])
	}
	if cg["name"] != "Vocab 1" {
		t.Fatalf("expected name=Vocab 1, got %v", cg["name"])
	}
	if got := conn["totalCount"].(float64); got != 1 {
		t.Fatalf("expected totalCount=1, got %v", got)
	}
}

func TestGraphQL_MyCardgroupsConnection_DoesNotLeakOtherUsers(t *testing.T) {
	f := newJWTFixture(t)
	ts, _ := newGraphQLTestServer(t, f)
	ctx := context.Background()

	subA := insertAuthUser(t, ctx)
	tokA := f.sign(t, subA)
	createTestCardgroup(t, ts.URL, tokA, "A's group")

	subB := insertAuthUser(t, ctx)
	tokB := f.sign(t, subB)

	// B sees zero cardgroups before creating any.
	resp := postGraphQL(t, ts.URL+"/query", `{"query":"{ myCardgroupsConnection(first: 100) { edges { node { id } } totalCount } }"}`, tokB)
	if errs, ok := resp["errors"].([]any); ok && len(errs) > 0 {
		t.Fatalf("myCardgroupsConnection (B, empty) errors: %v", errs)
	}
	connB, _ := resp["data"].(map[string]any)["myCardgroupsConnection"].(map[string]any)
	listB, _ := connB["edges"].([]any)
	if len(listB) != 0 {
		t.Fatalf("expected B to see 0 cardgroups, got %d", len(listB))
	}
	if got := connB["totalCount"].(float64); got != 0 {
		t.Fatalf("expected B totalCount=0 before creating any cardgroup, got %v", got)
	}

	// B creates one; now B sees exactly one and A still sees exactly one.
	createTestCardgroup(t, ts.URL, tokB, "B's group")

	respB2 := postGraphQL(t, ts.URL+"/query", `{"query":"{ myCardgroupsConnection(first: 100) { edges { node { id } } totalCount } }"}`, tokB)
	connB2, _ := respB2["data"].(map[string]any)["myCardgroupsConnection"].(map[string]any)
	listB2, _ := connB2["edges"].([]any)
	if len(listB2) != 1 {
		t.Fatalf("expected B to see 1 cardgroup, got %d", len(listB2))
	}
	if got := connB2["totalCount"].(float64); got != 1 {
		t.Fatalf("expected B totalCount=1 after creating one cardgroup, got %v", got)
	}

	respA2 := postGraphQL(t, ts.URL+"/query", `{"query":"{ myCardgroupsConnection(first: 100) { edges { node { id } } totalCount } }"}`, tokA)
	connA2, _ := respA2["data"].(map[string]any)["myCardgroupsConnection"].(map[string]any)
	listA2, _ := connA2["edges"].([]any)
	if len(listA2) != 1 {
		t.Fatalf("expected A to still see 1 cardgroup, got %d", len(listA2))
	}
	if got := connA2["totalCount"].(float64); got != 1 {
		t.Fatalf("expected A totalCount=1 (unaffected by B's create), got %v", got)
	}
}

// TestGraphQL_SetLastViewedCardgroup_HappyPath verifies that an authenticated
// user can record a cardgroup as last-viewed and the response carries
// __typename SetLastViewedCardgroupSuccess with the matching user and cardgroup.
func TestGraphQL_SetLastViewedCardgroup_HappyPath(t *testing.T) {
	f := newJWTFixture(t)
	ts, _ := newGraphQLTestServer(t, f)
	ctx := context.Background()
	sub := insertAuthUser(t, ctx)
	tok := f.sign(t, sub)

	cgID := createTestCardgroup(t, ts.URL, tok, "Last Viewed Group")

	body := fmt.Sprintf(
		`{"query":"mutation { setLastViewedCardgroup(cardgroupId: \"%s\") { __typename ... on SetLastViewedCardgroupSuccess { user { id lastViewedCardgroup { id } } } ... on InputValidationError { field message } } }"}`,
		cgID,
	)
	resp := postGraphQL(t, ts.URL+"/query", body, tok)

	if errs, ok := resp["errors"].([]any); ok && len(errs) > 0 {
		t.Fatalf("unexpected GraphQL errors: %v", errs)
	}
	data, _ := resp["data"].(map[string]any)
	payload, _ := data["setLastViewedCardgroup"].(map[string]any)
	if payload == nil {
		t.Fatalf("expected data.setLastViewedCardgroup, got nil; resp=%v", resp)
	}
	if payload["__typename"] != "SetLastViewedCardgroupSuccess" {
		t.Fatalf("expected SetLastViewedCardgroupSuccess, got %v; resp=%v", payload["__typename"], resp)
	}
	user, _ := payload["user"].(map[string]any)
	if user == nil {
		t.Fatalf("expected user in success payload, got nil; resp=%v", resp)
	}
	if user["id"] != sub {
		t.Fatalf("expected user.id=%q, got %v; resp=%v", sub, user["id"], resp)
	}
	lastViewed, _ := user["lastViewedCardgroup"].(map[string]any)
	if lastViewed == nil {
		t.Fatalf("expected user.lastViewedCardgroup, got nil; resp=%v", resp)
	}
	if lastViewed["id"] != cgID {
		t.Fatalf("expected lastViewedCardgroup.id=%q, got %v; resp=%v", cgID, lastViewed["id"], resp)
	}
}

func TestGraphQL_HandleSwipe_HappyPath(t *testing.T) {
	f := newJWTFixture(t)
	ts, db := newGraphQLTestServer(t, f)
	ctx := context.Background()
	sub := insertAuthUser(t, ctx)
	tok := f.sign(t, sub)

	cgID := createTestCardgroup(t, ts.URL, tok, "Swipe")
	firstID := createTestCard(t, ts.URL, tok, cgID, "front 1", "back 1")

	gqlQuery := fmt.Sprintf(`mutation {
		handleSwipe(input: {cardId: %s, cardgroupId: %s, rating: 4}) {
			__typename
			... on HandleSwipeSuccess { cardId }
			... on InputValidationError { field message }
		}
	}`, gqlStringLit(firstID), gqlStringLit(cgID))
	body, err := json.Marshal(map[string]string{"query": gqlQuery})
	if err != nil {
		t.Fatalf("json.Marshal body: %v", err)
	}
	resp := postGraphQL(t, ts.URL+"/query", string(body), tok)
	if errs, ok := resp["errors"].([]any); ok && len(errs) > 0 {
		t.Fatalf("handleSwipe errors: %v", errs)
	}
	payload, _ := resp["data"].(map[string]any)["handleSwipe"].(map[string]any)
	if payload == nil {
		t.Fatalf("expected handleSwipe payload; resp=%v", resp)
	}
	if payload["__typename"] != "HandleSwipeSuccess" {
		t.Fatalf("expected HandleSwipeSuccess, got %v; resp=%v", payload["__typename"], resp)
	}
	if payload["cardId"] != firstID {
		t.Fatalf("cardId=%v, want %s", payload["cardId"], firstID)
	}

	var swipeCount int64
	if err := db.GORM.WithContext(ctx).Table("swipe_records").Where("card_id = ?", firstID).Count(&swipeCount).Error; err != nil {
		t.Fatalf("count swipe_records: %v", err)
	}
	if swipeCount != 1 {
		t.Fatalf("swipe_records count=%d, want 1", swipeCount)
	}
	userCardFSRSRepo := repository.NewUserCardFSRSRepository(db.GORM)
	stateRows, err := userCardFSRSRepo.FindByUserAndCardIDs(ctx, sub, []string{firstID})
	if err != nil {
		t.Fatalf("find swiped user_card_fsrs: %v", err)
	}
	if stateRows[firstID] == nil || stateRows[firstID].State.Reps != 1 {
		t.Fatalf("user_card_fsrs reps=%v, want 1", stateRows[firstID])
	}
}

type failingSwipeRepo struct{ err error }

func (f failingSwipeRepo) CreateTx(context.Context, *gorm.DB, *domain.SwipeRecord) error {
	return f.err
}

func TestHandleSwipe_RollsBackWhenSwipeRecordInsertFails(t *testing.T) {
	f := newJWTFixture(t)
	ts, db := newGraphQLTestServer(t, f)
	ctx := context.Background()
	sub := insertAuthUser(t, ctx)
	tok := f.sign(t, sub)
	cgID := createTestCardgroup(t, ts.URL, tok, "Rollback")
	cardID := createTestCard(t, ts.URL, tok, cgID, "front", "back")

	cardRepo := repository.NewCardRepository(db.GORM)
	cardgroupRepo := repository.NewCardgroupRepository(db.GORM)
	userCardFSRSRepo := repository.NewUserCardFSRSRepository(db.GORM)
	logger := slog.New(slog.DiscardHandler)
	uc := usecase.NewSwipeUsecase(
		db.GORM,
		cardRepo,
		cardgroupRepo,
		failingSwipeRepo{err: errors.New("forced swipe insert failure")},
		service.NewFSRSScheduler(),
		userCardFSRSRepo,
		logger,
	)

	_, err := uc.HandleSwipe(auth.ContextWithUser(ctx, &auth.AuthUser{Sub: sub}), usecase.HandleSwipeInput{
		CardID:      cardID,
		CardgroupID: domain.CardgroupID(cgID),
		Rating:      4,
	})
	if err == nil {
		t.Fatal("expected forced error, got nil")
	}
	stateRows, err := userCardFSRSRepo.FindByUserAndCardIDs(ctx, sub, []string{cardID})
	if err != nil {
		t.Fatalf("find user_card_fsrs after: %v", err)
	}
	if len(stateRows) != 0 {
		t.Fatalf("user_card_fsrs row created despite rollback: %+v", stateRows)
	}
	var swipeCount int64
	if err := db.GORM.WithContext(ctx).Table("swipe_records").Where("card_id = ?", cardID).Count(&swipeCount).Error; err != nil {
		t.Fatalf("count swipe_records: %v", err)
	}
	if swipeCount != 0 {
		t.Fatalf("swipe_records count=%d, want 0", swipeCount)
	}
}

// panicUserRoleRepo is an embed base that satisfies repository.UserRoleRepository
// with every method panicking. Concrete stubs embed this and override only the
// methods their test exercises; any unexpected call fails loudly.
type panicUserRoleRepo struct{ repository.UserRoleRepository }

// failingCountRepo satisfies repository.UserRoleRepository with only CountAdmins
// implemented. All other methods panic via the embedded panicUserRoleRepo.
type failingCountRepo struct {
	panicUserRoleRepo
	err error
}

func (f failingCountRepo) CountAdmins(_ context.Context) (int64, error) {
	return 0, f.err
}

// existingAdminRepo satisfies repository.UserRoleRepository with CountAdmins
// returning a fixed count. Used by the deterministic tests for the zero-admin
// branch (count 0 → WARN) and the admin-exists branch (count > 0 → no WARN).
type existingAdminRepo struct {
	panicUserRoleRepo
	count int64
}

func (e existingAdminRepo) CountAdmins(_ context.Context) (int64, error) {
	return e.count, nil
}

// decodeLogRecords parses newline-delimited JSON log output from a bytes.Buffer
// and returns the decoded records. Fatals on malformed JSON.
func decodeLogRecords(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var records []map[string]any
	for _, line := range bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n")) {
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

// TestWarnIfNoAdmin_WarnOnCountError verifies that a DB failure in
// CountAdmins is non-fatal: warnIfNoAdmin emits a structured WARN with
// error_chain.root.stack and returns.
func TestWarnIfNoAdmin_WarnOnCountError(t *testing.T) {
	ctx := t.Context()

	// Use a stub that returns an eris error so the structural error_chain
	// assertion (root.stack non-empty) can be verified. Using eris.New here
	// matches the convention in docs/backend/error-wrapping/test-error-chain-shape-not-presence.md
	// — stubs must use eris.New so the assertion exercises the same code path
	// production hits.
	stub := failingCountRepo{err: eris.New("repository: simulated DB failure")}

	// Capture log output at WARN+ level.
	var buf bytes.Buffer
	logger := slog.New(logging.NewContextHandler(
		slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn}),
		func(_ context.Context) string { return "" },
	))

	warnIfNoAdmin(ctx, logger, stub)

	records := decodeLogRecords(t, &buf)

	// 1. The "admin count check failed" WARN must be present.
	const wantCountErrMsg = "admin bootstrap: admin count check failed"
	var countErrRec map[string]any
	for _, rec := range records {
		if rec["msg"] == wantCountErrMsg {
			countErrRec = rec
			break
		}
	}
	if countErrRec == nil {
		t.Fatalf("expected WARN log line %q not found in output: %s", wantCountErrMsg, buf.String())
	}

	// 2. Assert level is WARN.
	if got, _ := countErrRec["level"].(string); got != "WARN" {
		t.Errorf("want level=WARN, got %q", got)
	}

	// 3. Assert structural error_chain shape (root.stack non-empty).
	// See docs/backend/error-wrapping/test-error-chain-shape-not-presence.md.
	chain, ok := countErrRec["error_chain"].(map[string]any)
	if !ok {
		t.Fatalf("error_chain is not a JSON object: %T", countErrRec["error_chain"])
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

	// 4. The "no admin role-holder" WARN must NOT appear — the count failed,
	//    so we never learned whether adminCount == 0.
	const wantNoAdminMsg = "admin bootstrap: no admin role-holder exists"
	for _, rec := range records {
		if rec["msg"] == wantNoAdminMsg {
			t.Errorf("unexpected log line %q: should only appear when count succeeds with 0", wantNoAdminMsg)
		}
	}
}

// TestWarnIfNoAdmin_WarnOnStdlibCountError proves the eris.Wrap at the log
// site is load-bearing: a plain errors.New from the counter has no stack, so
// error_chain.root.stack is present only because warnIfNoAdmin wraps it.
func TestWarnIfNoAdmin_WarnOnStdlibCountError(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn}))

	warnIfNoAdmin(t.Context(), logger, failingCountRepo{err: errors.New("plain stdlib failure")})

	records := decodeLogRecords(t, &buf)
	if len(records) != 1 {
		t.Fatalf("want exactly 1 log record, got %d: %s", len(records), buf.String())
	}
	chain, _ := records[0]["error_chain"].(map[string]any)
	root, _ := chain["root"].(map[string]any)
	if stack, _ := root["stack"].([]any); len(stack) == 0 {
		t.Errorf("error_chain.root.stack must be non-empty for a stdlib counter error; got error_chain=%v", records[0]["error_chain"])
	}
}

// TestWarnIfNoAdmin_WarnsWhenCountIsZero drives the zero-admin branch with a
// stub, so it never skips, and pins the admin_count attribute the docs quote.
func TestWarnIfNoAdmin_WarnsWhenCountIsZero(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	warnIfNoAdmin(t.Context(), logger, existingAdminRepo{count: 0})

	records := decodeLogRecords(t, &buf)
	if len(records) != 1 {
		t.Fatalf("want exactly 1 log record, got %d: %s", len(records), buf.String())
	}
	rec := records[0]
	if rec["level"] != "WARN" || rec["msg"] != "admin bootstrap: no admin role-holder exists" {
		t.Errorf("want WARN %q, got level=%v msg=%v", "admin bootstrap: no admin role-holder exists", rec["level"], rec["msg"])
	}
	if got, ok := rec["admin_count"].(float64); !ok || got != 0 {
		t.Errorf("want admin_count=0 present, got %v (present=%v)", rec["admin_count"], ok)
	}
}

// TestGraphQL_ContentType_POST verifies that a GraphQL POST response carries
// the Content-Type header set by the transport.POST ResponseHeaders override.
func TestGraphQL_ContentType_POST(t *testing.T) {
	t.Parallel()
	ts := newTestServer(t)

	req, err := http.NewRequest(http.MethodPost, ts.URL+"/query", strings.NewReader(`{"query":"{ health }"}`))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer res.Body.Close()
	_, _ = io.ReadAll(res.Body)

	ct := res.Header.Get("Content-Type")
	if !strings.Contains(ct, "application/graphql-response+json") {
		t.Errorf("Content-Type = %q, want it to contain %q", ct, "application/graphql-response+json")
	}
}

// TestWarnIfNoAdmin_NoWarnWhenAdminExists covers the admin-exists branch:
// when at least one admin role-holder exists, warnIfNoAdmin emits no log lines.
func TestWarnIfNoAdmin_NoWarnWhenAdminExists(t *testing.T) {
	ctx := t.Context()

	// Stub returns count=1 (at least one admin already exists).
	stub := existingAdminRepo{count: 1}

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	warnIfNoAdmin(ctx, logger, stub)

	records := decodeLogRecords(t, &buf)
	if len(records) != 0 {
		t.Errorf("expected no log output when admin already exists, got: %s", buf.String())
	}
}

func TestServerConfigFromEnv(t *testing.T) {
	cases := []struct {
		name    string
		env     string
		want    time.Duration
		wantLog string
	}{
		{"empty uses default", "", defaultShutdownTimeout, ""},
		{"valid positive", "5s", 5 * time.Second, ""},
		{"invalid string uses default", "bad", defaultShutdownTimeout, "invalid SHUTDOWN_TIMEOUT"},
		{"zero uses default", "0s", defaultShutdownTimeout, "non-positive SHUTDOWN_TIMEOUT"},
		{"negative uses default", "-1s", defaultShutdownTimeout, "non-positive SHUTDOWN_TIMEOUT"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("SHUTDOWN_TIMEOUT", tc.env)
			var buf bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&buf, nil))
			cfg := serverConfigFromEnv(logger)
			if cfg.shutdownTimeout != tc.want {
				t.Errorf("shutdownTimeout = %v, want %v", cfg.shutdownTimeout, tc.want)
			}
			if tc.wantLog != "" && !strings.Contains(buf.String(), tc.wantLog) {
				t.Errorf("expected log to contain %q, got %q", tc.wantLog, buf.String())
			}
			if tc.wantLog == "" && buf.Len() > 0 {
				t.Errorf("expected no log output, got %q", buf.String())
			}
		})
	}
}

// TestServerConfigFromEnv_Introspection pins the single-predicate resolution of
// GRAPHQL_INTROSPECTION into the one introspectionEnabled flag. Only "on" enables
// introspection; "off", unset, and a stray value like "true" all disable it. The
// "true" case proves the fix: the prior split gates (one `== "on"`, one `!= "off"`)
// disagreed on "true", serving a Playground UI against a server with introspection
// disabled.
func TestServerConfigFromEnv_Introspection(t *testing.T) {
	cases := []struct {
		name string
		env  string
		want bool
	}{
		{"on enables", "on", true},
		{"off disables", "off", false},
		{"unset disables", "", false},
		{"stray value true disables", "true", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GRAPHQL_INTROSPECTION", tc.env)
			cfg := serverConfigFromEnv(slog.New(slog.DiscardHandler))
			if cfg.introspectionEnabled != tc.want {
				t.Errorf("introspectionEnabled = %v, want %v", cfg.introspectionEnabled, tc.want)
			}
		})
	}
}
