package main

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// Using the source path keeps the test independent of the working directory.
func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Join(filepath.Dir(file), "..", "..", "..")
	root = filepath.Clean(root)
	matches, err := filepath.Glob(filepath.Join(root, "schema", "*.graphql"))
	if err != nil {
		t.Fatalf("repoRoot: bad schema glob under %s: %v", root, err)
	}
	if len(matches) == 0 {
		t.Fatalf("repoRoot: schema/*.graphql not found under %s", root)
	}
	return root
}

func liveInputs(t *testing.T) (schemaPath, resolverPath, resolverStructPath, usecaseDir, allowlistPath string) {
	t.Helper()
	root := repoRoot(t)
	backend := filepath.Join(root, "backend")
	schemaPath = filepath.Join(root, "schema", "*.graphql")
	resolverPath = filepath.Join(backend, "graph", "resolver", "*.resolvers.go")
	resolverStructPath = filepath.Join(backend, "graph", "resolver", "resolver.go")
	usecaseDir = filepath.Join(backend, "internal", "usecase")
	allowlistPath = filepath.Join(backend, "cmd", "schema-lint", "allowlist.txt")
	return
}

func runLivePipeline(t *testing.T, al Allowlist) ([]Violation, []Drift) {
	t.Helper()
	schemaPath, resolverPath, resolverStructPath, usecaseDir, _ := liveInputs(t)

	schemaPaths, err := expandPathList(schemaPath)
	if err != nil {
		t.Fatalf("expand schema paths: %v", err)
	}
	schemaMutations, err := SchemaWalk(schemaPaths)
	if err != nil {
		t.Fatalf("SchemaWalk: %v", err)
	}
	resolverPaths, err := expandPathList(resolverPath)
	if err != nil {
		t.Fatalf("expand resolver paths: %v", err)
	}
	resolverResult, err := ResolverWalkFiles(resolverPaths)
	if err != nil {
		t.Fatalf("ResolverWalkFiles: %v", err)
	}
	usecaseMethods, err := UsecaseWalk(usecaseDir)
	if err != nil {
		t.Fatalf("UsecaseWalk: %v", err)
	}
	fieldMap, err := LoadResolverFieldMap(resolverStructPath)
	if err != nil {
		t.Fatalf("LoadResolverFieldMap: %v", err)
	}

	cfg := ClassifierConfig{InterfaceToImpl: interfaceToImpl}
	return Classify(schemaMutations, resolverResult, usecaseMethods, fieldMap, al, cfg)
}

func TestIntegration_LiveTree_NoViolations(t *testing.T) {
	_, _, _, _, allowlistPath := liveInputs(t)

	al, err := LoadAllowlist(allowlistPath)
	if err != nil {
		t.Fatalf("LoadAllowlist: %v", err)
	}

	violations, drifts := runLivePipeline(t, al)

	if diff := cmp.Diff([]Violation(nil), violations); diff != "" {
		t.Errorf("unexpected violations (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]Drift(nil), drifts); diff != "" {
		t.Errorf("unexpected drifts (-want +got):\n%s", diff)
	}
}

func TestIntegration_AllowlistReleaseValve(t *testing.T) {
	_, _, _, _, allowlistPath := liveInputs(t)

	al, err := LoadAllowlist(allowlistPath)
	if err != nil {
		t.Fatalf("LoadAllowlist: %v", err)
	}

	const targetMutation = "importCards"
	if _, present := al[targetMutation]; !present {
		t.Fatalf("test precondition failed: %q not found in allowlist; update the test if the mutation was promoted", targetMutation)
	}
	delete(al, targetMutation)

	violations, _ := runLivePipeline(t, al)

	found := false
	for _, v := range violations {
		if v.Mutation == targetMutation {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected a violation for %q after removing it from the allowlist, but none was reported; violations: %v", targetMutation, violations)
	}
}

func TestIntegration_LiveTree_NoAllowlistRot(t *testing.T) {
	schemaPath, resolverPath, resolverStructPath, usecaseDir, allowlistPath := liveInputs(t)

	al, err := LoadAllowlist(allowlistPath)
	if err != nil {
		t.Fatalf("LoadAllowlist: %v", err)
	}

	schemaPaths, err := expandPathList(schemaPath)
	if err != nil {
		t.Fatalf("expand schema paths: %v", err)
	}
	schemaMutations, err := SchemaWalk(schemaPaths)
	if err != nil {
		t.Fatalf("SchemaWalk: %v", err)
	}
	resolverPaths, err := expandPathList(resolverPath)
	if err != nil {
		t.Fatalf("expand resolver paths: %v", err)
	}
	resolverResult, err := ResolverWalkFiles(resolverPaths)
	if err != nil {
		t.Fatalf("ResolverWalkFiles: %v", err)
	}
	usecaseMethods, err := UsecaseWalk(usecaseDir)
	if err != nil {
		t.Fatalf("UsecaseWalk: %v", err)
	}
	fieldMap, err := LoadResolverFieldMap(resolverStructPath)
	if err != nil {
		t.Fatalf("LoadResolverFieldMap: %v", err)
	}

	cfg := ClassifierConfig{InterfaceToImpl: interfaceToImpl}
	rotten := AllowlistRotEntries(schemaMutations, resolverResult, usecaseMethods, fieldMap, al, cfg)

	if len(rotten) != 0 {
		t.Errorf("allowlist rot detected; remove these stale entries from allowlist.txt: %v", rotten)
	}
}

func TestIntegration_PromotedMutations_NotInAllowlist_NotViolation(t *testing.T) {
	_, _, _, _, allowlistPath := liveInputs(t)

	al, err := LoadAllowlist(allowlistPath)
	if err != nil {
		t.Fatalf("LoadAllowlist: %v", err)
	}

	violations, _ := runLivePipeline(t, al)

	promoted := []string{"updateRole", "adminEditUser", "updateProfile", "updateCardgroup", "updateCard", "handleSwipe"}
	for _, mutation := range promoted {
		t.Run(mutation, func(t *testing.T) {
			if _, present := al[mutation]; present {
				t.Errorf("%s is in the allowlist but should have been promoted; remove it from allowlist.txt", mutation)
			}
			for _, v := range violations {
				if v.Mutation == mutation {
					t.Errorf("unexpected violation for %s: %+v (promotion should have eliminated the bare return type)", mutation, v)
				}
			}
		})
	}
}

func TestInterfaceToImpl_CoversEveryResolverField(t *testing.T) {
	t.Parallel()

	fields, err := LoadResolverFieldMap("../../graph/resolver/resolver.go")
	if err != nil {
		t.Fatal(err)
	}
	methods, err := UsecaseWalk("../../internal/usecase")
	if err != nil {
		t.Fatal(err)
	}

	fieldTypes := make(map[string]bool)
	for field, typ := range fields {
		fieldTypes[typ] = true
		if _, ok := interfaceToImpl[typ]; !ok {
			t.Errorf("Resolver.%s has no interfaceToImpl entry for %s", field, typ)
		}
	}
	receivers := make(map[string]bool)
	for _, method := range methods {
		receivers[strings.TrimPrefix(method.ReceiverType, "*")] = true
	}
	for typ, impl := range interfaceToImpl {
		if !fieldTypes[typ] {
			t.Errorf("interfaceToImpl entry %s has no Resolver field", typ)
		}
		if !receivers[impl] {
			t.Errorf("interfaceToImpl maps %s to unknown usecase receiver %s", typ, impl)
		}
	}
}
