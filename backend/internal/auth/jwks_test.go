package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestConfigFromEnv_MissingVariableIsNamed(t *testing.T) {
	t.Setenv("SUPABASE_JWKS_URL", "http://example/jwks")
	t.Setenv("SUPABASE_JWT_AUDIENCE", "authenticated")
	t.Setenv("SUPABASE_JWT_ISSUER", "http://127.0.0.1:54321/auth/v1")
	for _, name := range []string{"SUPABASE_JWKS_URL", "SUPABASE_JWT_AUDIENCE", "SUPABASE_JWT_ISSUER"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "")
			if _, err := ConfigFromEnv(); err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("ConfigFromEnv error = %v, want error naming %s", err, name)
			}
		})
	}
}

func TestConfigFromEnv_AllSet(t *testing.T) {
	t.Setenv("SUPABASE_JWKS_URL", "http://example/jwks")
	t.Setenv("SUPABASE_JWT_AUDIENCE", "authenticated")
	t.Setenv("SUPABASE_JWT_ISSUER", "http://127.0.0.1:54321/auth/v1")
	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if cfg.JWKSURL == "" || cfg.Audience == "" || cfg.Issuer == "" {
		t.Fatalf("unexpected empty field in %+v", cfg)
	}
}

func TestNewJWKSKeyfunc_FetchFailure(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	t.Cleanup(ts.Close)

	_, err := NewJWKSKeyfunc(context.Background(), Config{
		JWKSURL: ts.URL, Audience: "authenticated", Issuer: "http://iss",
	})
	if err == nil {
		t.Fatal("expected error for JWKS fetch failure at boot")
	}
}
