package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestRun_UnknownMode_ExitsTwo(t *testing.T) {
	t.Parallel()

	var stderr bytes.Buffer
	code := run([]string{"-mode=strict"}, io.Discard, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "-mode must be 'error' or 'warn'") {
		t.Fatalf("unknown mode: want exit 2 and mode error, got %d: %s", code, stderr.String())
	}
}

func TestRun_UnreadableInput_ExitsTwo(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	schema, resolver, resolverStruct, usecase, allowlist := syntheticFixtures(t, dir)
	for _, tc := range []struct {
		flag string
		want string
	}{
		{"-resolver=", "resolver walk failed"},
		{"-usecase=", "usecase walk failed"},
		{"-resolver-struct=", "resolver struct parse failed"},
		{"-allowlist=", "allowlist load failed"},
	} {
		t.Run(tc.flag, func(t *testing.T) {
			args := buildSyntheticArgs("error", schema, resolver, resolverStruct, usecase, allowlist)
			for i, arg := range args {
				if strings.HasPrefix(arg, tc.flag) {
					args[i] = tc.flag + filepath.Join(dir, "missing")
				}
			}
			var stderr bytes.Buffer
			code := run(args, io.Discard, &stderr)
			if code != 2 || !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("want exit 2 and %q, got %d: %s", tc.want, code, stderr.String())
			}
		})
	}
}

func TestRun_AllowlistRot_PrintsEntry(t *testing.T) {
	t.Parallel()

	schema, resolver, resolverStruct, usecase, allowlist := syntheticFixtures(t, t.TempDir())
	if err := os.WriteFile(allowlist, []byte("ghostMutation\n"), 0o644); err != nil {
		t.Fatalf("write allowlist: %v", err)
	}
	args := buildSyntheticArgs("warn", schema, resolver, resolverStruct, usecase, allowlist)
	var stderr bytes.Buffer
	run(args, io.Discard, &stderr)
	if !strings.Contains(stderr.String(), "allowlist-rot: ghostMutation") {
		t.Errorf("missing allowlist-rot entry: %s", stderr.String())
	}
}

func TestRun_WarnMode_Drift_ExitsZero(t *testing.T) {
	t.Parallel()

	schema, resolver, resolverStruct, usecase, allowlist := syntheticFixtures(t, t.TempDir())
	data, err := os.ReadFile(schema)
	if err != nil {
		t.Fatalf("read schema: %v", err)
	}
	data = append(data, "extend type Mutation { missingResolver: Role! }\n"...)
	if err := os.WriteFile(schema, data, 0o644); err != nil {
		t.Fatalf("write schema: %v", err)
	}
	args := buildSyntheticArgs("warn", schema, resolver, resolverStruct, usecase, allowlist)
	var stderr bytes.Buffer
	code := run(args, io.Discard, &stderr)
	if code != 0 || !strings.Contains(stderr.String(), "drift:") {
		t.Fatalf("want exit 0 and drift warning, got %d: %s", code, stderr.String())
	}
}

func TestExpandPathList(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.go"), filepath.Join(dir, "b.go")
	for _, path := range []string{a, b} {
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatalf("create %s: %v", path, err)
		}
	}

	for _, tc := range []struct {
		name    string
		input   string
		want    []string
		wantErr string
	}{
		{"sort and deduplicate", b + ", " + a + ",," + a, []string{a, b}, ""},
		{"glob overlaps explicit path", filepath.Join(dir, "*.go") + "," + a, []string{a, b}, ""},
		{"empty", "", nil, "no paths provided"},
		{"unmatched glob", filepath.Join(dir, "*.txt"), nil, "matched no files"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := expandPathList(tc.input)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("expandPathList: got %v, want error containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("expandPathList: %v", err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("paths mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
