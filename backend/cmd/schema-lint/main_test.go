package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func syntheticFixtures(t *testing.T, dir string) (schemaPath, resolverPath, resolverStructPath, usecaseDir, allowlistPath string) {
	t.Helper()

	schemaContent := `type Query { health: String! }
type Role { id: ID! name: String! }
type Mutation { bareRole(id: ID!): Role! }
`
	schemaPath = filepath.Join(dir, "schema.graphql")
	if err := os.WriteFile(schemaPath, []byte(schemaContent), 0o644); err != nil {
		t.Fatalf("write schema: %v", err)
	}

	resolverContent := `package resolver
import "context"
type mutationResolver struct { RoleUC roleUsecaseIface }
type roleUsecaseIface interface { Manage(ctx context.Context, id string) (interface{}, error) }
func (r *mutationResolver) BareRole(ctx context.Context, id string) (interface{}, error) {
	return r.RoleUC.Manage(ctx, id)
}
`
	resolverPath = filepath.Join(dir, "schema.resolvers.go")
	if err := os.WriteFile(resolverPath, []byte(resolverContent), 0o644); err != nil {
		t.Fatalf("write resolver: %v", err)
	}

	resolverStructContent := `package resolver
type Resolver struct { RoleUC *roleUsecase }
`
	resolverStructPath = filepath.Join(dir, "resolver.go")
	if err := os.WriteFile(resolverStructPath, []byte(resolverStructContent), 0o644); err != nil {
		t.Fatalf("write resolver struct: %v", err)
	}

	usecaseDir = filepath.Join(dir, "usecase")
	if err := os.MkdirAll(usecaseDir, 0o755); err != nil {
		t.Fatalf("mkdir usecase: %v", err)
	}
	usecaseContent := `package usecase
import (
	"context"
	"backend/internal/usecase/ucerr"
)
type roleUsecase struct{}
func (u *roleUsecase) Manage(ctx context.Context, id string) (interface{}, error) {
	if id == "" { return nil, ucerr.NewValidationError("id", "required") }
	return nil, nil
}
`
	if err := os.WriteFile(filepath.Join(usecaseDir, "role.go"), []byte(usecaseContent), 0o644); err != nil {
		t.Fatalf("write usecase: %v", err)
	}

	allowlistPath = filepath.Join(dir, "allowlist.txt")
	if err := os.WriteFile(allowlistPath, []byte(""), 0o644); err != nil {
		t.Fatalf("write allowlist: %v", err)
	}

	return
}

func buildSyntheticArgs(mode, schemaPath, resolverPath, resolverStructPath, usecaseDir, allowlistPath string) []string {
	return []string{
		"-mode=" + mode,
		"-schema=" + schemaPath,
		"-resolver=" + resolverPath,
		"-resolver-struct=" + resolverStructPath,
		"-usecase=" + usecaseDir,
		"-allowlist=" + allowlistPath,
	}
}

func TestRun_WarnMode_SyntheticViolation_ExitsZero(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	schemaPath, resolverPath, resolverStructPath, usecaseDir, allowlistPath := syntheticFixtures(t, dir)

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	args := buildSyntheticArgs("warn", schemaPath, resolverPath, resolverStructPath, usecaseDir, allowlistPath)
	code := run(args, stdout, stderr)

	if code != 0 {
		t.Fatalf("run -mode=warn with violation: want exit 0, got %d\nstdout: %s\nstderr: %s",
			code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "violation:") {
		t.Errorf("stderr does not contain 'violation:' prefix:\n%s", stderr.String())
	}
}

func TestRun_ErrorMode_NoViolation_ExitsZero(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	schemaPath, resolverPath, resolverStructPath, usecaseDir, allowlistPath := syntheticFixtures(t, dir)

	if err := os.WriteFile(allowlistPath, []byte("bareRole\n"), 0o644); err != nil {
		t.Fatalf("write allowlist: %v", err)
	}
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	args := buildSyntheticArgs("error", schemaPath, resolverPath, resolverStructPath, usecaseDir, allowlistPath)
	code := run(args, stdout, stderr)

	if code != 0 {
		t.Fatalf("run -mode=error without violations: want exit 0, got %d\nstdout: %s\nstderr: %s",
			code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "0 violations, 0 drifts") {
		t.Errorf("unexpected stdout: %s", stdout.String())
	}
}

func TestRun_GlobInputs_SyntheticViolation_ExitsOne(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	schemaPath, resolverPath, resolverStructPath, usecaseDir, allowlistPath := syntheticFixtures(t, dir)

	if err := os.WriteFile(filepath.Join(dir, "base.graphql"), []byte("extend type Query { noop: String }\n"), 0o644); err != nil {
		t.Fatalf("write extra schema: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "base.resolvers.go"), []byte("package resolver\n"), 0o644); err != nil {
		t.Fatalf("write extra resolver: %v", err)
	}
	if err := os.Rename(schemaPath, filepath.Join(dir, "feature.graphql")); err != nil {
		t.Fatalf("rename schema: %v", err)
	}
	if err := os.Rename(resolverPath, filepath.Join(dir, "feature.resolvers.go")); err != nil {
		t.Fatalf("rename resolver: %v", err)
	}

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	args := buildSyntheticArgs(
		"error",
		filepath.Join(dir, "*.graphql"),
		filepath.Join(dir, "*.resolvers.go"),
		resolverStructPath,
		usecaseDir,
		allowlistPath,
	)
	code := run(args, stdout, stderr)

	if code != 1 {
		t.Fatalf("run -mode=error with glob inputs: want exit 1, got %d\nstdout: %s\nstderr: %s",
			code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "violation:") {
		t.Errorf("stderr does not contain 'violation:' prefix:\n%s", stderr.String())
	}
}

func TestRun_BadFlag_ExitsTwo(t *testing.T) {
	t.Parallel()

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := run([]string{"-not-a-real-flag"}, stdout, stderr)
	if code != 2 {
		t.Fatalf("run with bad flag: want exit 2, got %d\nstderr: %s", code, stderr.String())
	}
}

func TestRun_MissingSchemaFile_ExitsTwo(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	nonExistent := filepath.Join(dir, "no-such-schema.graphql")

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	code := run([]string{"-schema=" + nonExistent}, stdout, stderr)
	if code != 2 {
		t.Fatalf("run with missing schema: want exit 2, got %d\nstderr: %s", code, stderr.String())
	}
	if stderr.Len() == 0 {
		t.Error("expected non-empty stderr on missing schema file")
	}
}

func TestRun_DriftOnly_ErrorMode_ExitsOne(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	schemaContent := `type Query { health: String! }
type Ghost { id: ID! }
type Mutation { ghostMutation(id: ID!): Ghost! }
`
	schemaPath := filepath.Join(dir, "schema.graphql")
	if err := os.WriteFile(schemaPath, []byte(schemaContent), 0o644); err != nil {
		t.Fatalf("write schema: %v", err)
	}

	resolverContent := `package resolver
type mutationResolver struct{}
`
	resolverPath := filepath.Join(dir, "schema.resolvers.go")
	if err := os.WriteFile(resolverPath, []byte(resolverContent), 0o644); err != nil {
		t.Fatalf("write resolver: %v", err)
	}

	resolverStructContent := `package resolver
type Resolver struct{}
`
	resolverStructPath := filepath.Join(dir, "resolver.go")
	if err := os.WriteFile(resolverStructPath, []byte(resolverStructContent), 0o644); err != nil {
		t.Fatalf("write resolver struct: %v", err)
	}

	usecaseDir := filepath.Join(dir, "usecase")
	if err := os.MkdirAll(usecaseDir, 0o755); err != nil {
		t.Fatalf("mkdir usecase: %v", err)
	}
	usecaseContent := `package usecase
type stubUsecase struct{}
func (u *stubUsecase) Noop() {}
`
	if err := os.WriteFile(filepath.Join(usecaseDir, "stub.go"), []byte(usecaseContent), 0o644); err != nil {
		t.Fatalf("write usecase: %v", err)
	}

	allowlistPath := filepath.Join(dir, "allowlist.txt")
	if err := os.WriteFile(allowlistPath, []byte(""), 0o644); err != nil {
		t.Fatalf("write allowlist: %v", err)
	}

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	args := buildSyntheticArgs("error", schemaPath, resolverPath, resolverStructPath, usecaseDir, allowlistPath)
	code := run(args, stdout, stderr)

	if code != 1 {
		t.Fatalf("drift-only run -mode=error: want exit 1, got %d\nstdout: %s\nstderr: %s",
			code, stdout.String(), stderr.String())
	}
	stderrStr := stderr.String()
	if strings.Contains(stderrStr, "violation:") {
		t.Errorf("expected drift-only stderr without 'violation:' prefix, got: %s", stderrStr)
	}
	if !strings.Contains(stderrStr, "drift:") {
		t.Errorf("expected drift-only stderr to contain 'drift:' prefix, got: %s", stderrStr)
	}
}
