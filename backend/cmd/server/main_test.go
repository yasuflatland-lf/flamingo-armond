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

	"backend/graph/resolver"
	"backend/internal/auth"
	"backend/internal/database"
	"backend/internal/database/testsupport"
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
		"postgres:17-alpine",
		tcpostgres.WithDatabase("flamingo_test"),
		tcpostgres.WithUsername("test"),
		tcpostgres.WithPassword("test"),
		// The default wait can race with the PostgreSQL restart during initialization.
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
	ts := httptest.NewServer(newRouter(resolver.NewResolver(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil), stubDisplayNameGate{}, noopAuthMW, loaderDeps{}, ping.New(nil, "test-token"), nil, serverConfigFromEnv(slog.Default()).introspectionEnabled))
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

	if res.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want %d", res.StatusCode, http.StatusOK)
	}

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

func TestRootEndpoint_Head(t *testing.T) {
	t.Parallel()
	ts := newTestServer(t)

	res, err := http.Head(ts.URL + "/")
	if err != nil {
		t.Fatalf("HEAD %s/: %v", ts.URL, err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want %d", res.StatusCode, http.StatusOK)
	}
}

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
	adminGate := usecase.NewAdminGate(authSvc, repos.userRole)

	resolvers, pingHandler, notionSyncHandler, err := buildResolver(
		repos, adminGate, slog.New(slog.DiscardHandler),
		notionsync.EnvConfig{}, true, "ping-token",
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
	adminGate := usecase.NewAdminGate(authSvc, repos.userRole)

	resolvers, _, _, err := buildResolver(
		repos, adminGate, slog.New(slog.DiscardHandler),
		notionsync.EnvConfig{}, false, "ping-token",
	)
	if err == nil {
		t.Fatal("expected error from invalid NOTION_MAX_ATTEMPTS, got nil")
	}
	if resolvers != nil {
		t.Fatal("expected nil resolver on error")
	}
}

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

func TestQueryEndpoint_RejectsOversizedBody(t *testing.T) {
	t.Parallel()
	ts := newTestServer(t)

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

func TestQueryEndpoint_AcceptsLargePayloadUnderCap(t *testing.T) {
	t.Parallel()
	ts := newTestServer(t)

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
	// RFC 7518 §6.2.1 requires full-width coordinates, including leading zeros.
	// Uncompressed SEC1 P-256 encoding is 0x04 followed by 32 bytes each for X and Y.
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

// The handle_new_user trigger creates the matching public.users row.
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

func insertNamedAuthUser(t *testing.T, ctx context.Context) string {
	t.Helper()
	id := insertAuthUser(t, ctx)
	pool, err := pgxpool.New(ctx, testDBURL)
	require.NoError(t, err)
	defer pool.Close()
	result, err := pool.Exec(ctx, "UPDATE public.users SET display_name = $1 WHERE id = $2", "Alice", id)
	require.NoError(t, err)
	require.EqualValues(t, 1, result.RowsAffected())
	return id
}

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

func TestGraphQL_UserWithoutDisplayName_OnlyProfileOperationsPass(t *testing.T) {
	f := newJWTFixture(t)
	ts, db := newGraphQLTestServer(t, f)
	id := insertAuthUser(t, t.Context())
	token := f.sign(t, id)
	url := ts.URL + "/query"
	const create = `{"query":"mutation { createCardgroup(input: {name: \"Deck\"}) { __typename } }"}`
	blocked := postGraphQL(t, url, create, token)
	requireDisplayNameError(t, blocked)
	var count int64
	require.NoError(t, db.GORM.Table("public.cardgroups").Where("owner_id = ?", id).Count(&count).Error)
	require.Zero(t, count)

	updated := postGraphQL(t, url, `{"query":"mutation { updateProfile(input: {displayName: \"Alice\"}) { __typename } }"}`, token)
	require.Empty(t, updated["errors"])
	require.Equal(t, map[string]any{"updateProfile": map[string]any{"__typename": "UpdateProfileSuccess"}}, updated["data"])
	created := postGraphQL(t, url, create, token)
	require.Empty(t, created["errors"])
	require.Equal(t, map[string]any{"createCardgroup": map[string]any{"__typename": "CreateCardgroupSuccess"}}, created["data"])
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

func build101ComplexityQuery() string {
	var sb strings.Builder
	sb.WriteString(`{"query":"query {`)
	for i := 1; i <= 21; i++ {
		fmt.Fprintf(&sb, " a%d: me { id displayName bio avatarUrl }", i)
	}
	sb.WriteString(` }"}`)
	return sb.String()
}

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

func getStatus(t *testing.T, url string) int {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer res.Body.Close()
	return res.StatusCode
}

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
	// The operation span name can vary across otelgqlgen versions.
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

func TestGraphQL_PropagatesTraceparent(t *testing.T) {
	exp, flush := installInMemoryTracer(t)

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

	// Spans can share a new trace ID even if otelhttp ignores the incoming parent.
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

func gqlStringLit(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

func TestGraphQL_CreateCardgroup_Then_MyCardgroupsConnection(t *testing.T) {
	f := newJWTFixture(t)
	ts, _ := newGraphQLTestServer(t, f)
	ctx := context.Background()
	sub := insertNamedAuthUser(t, ctx)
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

	subA := insertNamedAuthUser(t, ctx)
	tokA := f.sign(t, subA)
	createTestCardgroup(t, ts.URL, tokA, "A's group")

	subB := insertNamedAuthUser(t, ctx)
	tokB := f.sign(t, subB)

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

func TestGraphQL_SetLastViewedCardgroup_HappyPath(t *testing.T) {
	f := newJWTFixture(t)
	ts, _ := newGraphQLTestServer(t, f)
	ctx := context.Background()
	sub := insertNamedAuthUser(t, ctx)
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
	sub := insertNamedAuthUser(t, ctx)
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

type panicUserRoleRepo struct{ repository.UserRoleRepository }

type failingCountRepo struct {
	panicUserRoleRepo
	err error
}

func (f failingCountRepo) CountAdmins(_ context.Context) (int64, error) {
	return 0, f.err
}

type existingAdminRepo struct {
	panicUserRoleRepo
	count int64
}

func (e existingAdminRepo) CountAdmins(_ context.Context) (int64, error) {
	return e.count, nil
}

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

func TestWarnIfNoAdmin_WarnOnCountError(t *testing.T) {
	ctx := t.Context()

	stub := failingCountRepo{err: eris.New("repository: simulated DB failure")}

	var buf bytes.Buffer
	logger := slog.New(logging.NewContextHandler(
		slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn}),
		func(_ context.Context) string { return "" },
	))

	warnIfNoAdmin(ctx, logger, stub)

	records := decodeLogRecords(t, &buf)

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

	if got, _ := countErrRec["level"].(string); got != "WARN" {
		t.Errorf("want level=WARN, got %q", got)
	}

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

	const wantNoAdminMsg = "admin bootstrap: no admin role-holder exists"
	for _, rec := range records {
		if rec["msg"] == wantNoAdminMsg {
			t.Errorf("unexpected log line %q: should only appear when count succeeds with 0", wantNoAdminMsg)
		}
	}
}

// A plain errors.New has no stack, so only the eris wrapper can supply one.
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

func TestWarnIfNoAdmin_NoWarnWhenAdminExists(t *testing.T) {
	ctx := t.Context()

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
