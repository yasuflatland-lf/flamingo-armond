package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"pgregory.net/rapid"
)

func noIfaceConfig() ClassifierConfig { return ClassifierConfig{} }

func makeAllowlist(names ...string) Allowlist {
	al := make(Allowlist, len(names))
	for _, n := range names {
		al[n] = struct{}{}
	}
	return al
}

func TestClassify_ViolationAndRotTruthTable(t *testing.T) {
	t.Parallel()
	cases := []struct{ bare, emits, listed bool }{
		{false, false, false},
		{false, false, true},
		{false, true, false},
		{false, true, true},
		{true, false, false},
		{true, false, true},
		{true, true, false},
		{true, true, true},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("bare=%t/emits=%t/listed=%t", tc.bare, tc.emits, tc.listed), func(t *testing.T) {
			schema := []MutationReturn{{Field: "updateRole", ReturnType: "Role!", IsBare: tc.bare}}
			resolver := ResolverWalkResult{Mappings: []ResolverMapping{{
				MutationField: "updateRole", ResolverMethod: "UpdateRole",
				UsecaseCalls: []UsecaseCall{{Selector: "AdminRoleUC", Method: "Update"}},
			}}}
			methods := []UsecaseMethod{{ReceiverType: "*adminRoleUsecase", Method: "Update", EmitsTypedError: tc.emits}}
			fields := map[string]string{"AdminRoleUC": "adminRoleUsecase"}
			al := makeAllowlist()
			if tc.listed {
				al["updateRole"] = struct{}{}
			}

			violations, drifts := Classify(schema, resolver, methods, fields, al, noIfaceConfig())
			if len(drifts) != 0 {
				t.Errorf("unexpected drifts: %v", drifts)
			}
			var want []Violation
			if tc.bare && tc.emits && !tc.listed {
				want = []Violation{{Mutation: "updateRole", ReturnType: "Role!", ResolverMethod: "UpdateRole", UsecaseTarget: "AdminRoleUC.Update"}}
			}
			if diff := cmp.Diff(want, violations); diff != "" {
				t.Errorf("violations (-want +got):\n%s", diff)
			}
			var wantRot []string
			if tc.listed && !(tc.bare && tc.emits) {
				wantRot = []string{"updateRole"}
			}
			rot := AllowlistRotEntries(schema, resolver, methods, fields, al, noIfaceConfig())
			if diff := cmp.Diff(wantRot, rot); diff != "" {
				t.Errorf("rot (-want +got):\n%s", diff)
			}
		})
	}
}

func violationNames(violations []Violation) []string {
	var names []string
	for _, v := range violations {
		names = append(names, v.Mutation)
	}
	return names
}

func TestClassify_Properties(t *testing.T) {
	t.Parallel()
	fields := map[string]string{"CardUC": "cardUsecase", "RoleUC": "roleUsecase"}
	targets := []struct {
		selector, method string
		emits            bool
	}{
		{"CardUC", "Create", true},
		{"CardUC", "Update", false},
		{"RoleUC", "Create", false},
		{"RoleUC", "Update", true},
	}
	var methods []UsecaseMethod
	for _, target := range targets {
		methods = append(methods, UsecaseMethod{
			ReceiverType: "*" + fields[target.selector], Method: target.method, EmitsTypedError: target.emits,
		})
	}
	rapid.Check(t, func(t *rapid.T) {
		var schema []MutationReturn
		var resolver ResolverWalkResult
		al := makeAllowlist()
		var wantNames, wantRot []string
		n := rapid.IntRange(0, 6).Draw(t, "mutations")
		for i := range n {
			name := fmt.Sprintf("mutation%d", n-i)
			bare := rapid.Bool().Draw(t, "bare")
			listed := rapid.Bool().Draw(t, "listed")
			schema = append(schema, MutationReturn{Field: name, ReturnType: "Result", IsBare: bare})
			mapping := ResolverMapping{MutationField: name, ResolverMethod: fmt.Sprintf("Mutation%d", n-i)}
			emits := false
			for range rapid.IntRange(0, 3).Draw(t, "calls") {
				target := rapid.SampledFrom(targets).Draw(t, "target")
				mapping.UsecaseCalls = append(mapping.UsecaseCalls, UsecaseCall{Selector: target.selector, Method: target.method})
				emits = emits || target.emits
			}
			resolver.Mappings = append(resolver.Mappings, mapping)
			if listed {
				al[name] = struct{}{}
			}
			if bare && emits && !listed {
				wantNames = append(wantNames, name)
			}
			if listed && !(bare && emits) {
				wantRot = append(wantRot, name)
			}
		}
		if rapid.Bool().Draw(t, "unknown") {
			al["unknown"] = struct{}{}
			wantRot = append(wantRot, "unknown")
		}
		slices.Sort(wantNames)
		slices.Sort(wantRot)

		violations, drifts := Classify(schema, resolver, methods, fields, al, noIfaceConfig())
		if len(drifts) != 0 {
			t.Fatalf("unexpected drifts: %v", drifts)
		}
		names := violationNames(violations)
		rot := AllowlistRotEntries(schema, resolver, methods, fields, al, noIfaceConfig())
		if diff := cmp.Diff(wantNames, names); diff != "" {
			t.Errorf("violations (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(wantRot, rot); diff != "" {
			t.Errorf("rot (-want +got):\n%s", diff)
		}
		for _, name := range names {
			if slices.Contains(rot, name) {
				t.Errorf("%s is both a violation and a stale entry", name)
			}
		}

		schema = rapid.Permutation(schema).Draw(t, "schema")
		resolver.Mappings = rapid.Permutation(resolver.Mappings).Draw(t, "mappings")
		shuffledMethods := rapid.Permutation(methods).Draw(t, "methods")
		shuffled, drifts := Classify(schema, resolver, shuffledMethods, fields, al, noIfaceConfig())
		if len(drifts) != 0 {
			t.Errorf("unexpected drifts after shuffle: %v", drifts)
		}
		if diff := cmp.Diff(violations, shuffled); diff != "" {
			t.Errorf("violations after shuffle (-before +after):\n%s", diff)
		}
		shuffledRot := AllowlistRotEntries(schema, resolver, shuffledMethods, fields, al, noIfaceConfig())
		if diff := cmp.Diff(rot, shuffledRot); diff != "" {
			t.Errorf("rot after shuffle (-before +after):\n%s", diff)
		}

		for i, m := range resolver.Mappings {
			resolver.Mappings[i].UsecaseCalls = rapid.Permutation(m.UsecaseCalls).Draw(t, "call order")
		}
		// The first call determines UsecaseTarget.
		reordered, _ := Classify(schema, resolver, shuffledMethods, fields, al, noIfaceConfig())
		if diff := cmp.Diff(names, violationNames(reordered)); diff != "" {
			t.Errorf("violations after reordering calls (-before +after):\n%s", diff)
		}
	})
}

func TestClassify_SchemaSideDrift_NoResolverMethod(t *testing.T) {
	t.Parallel()

	schema := []MutationReturn{
		{Field: "updateRole", ReturnType: "Role!", IsBare: true},
	}
	resolver := ResolverWalkResult{
		Mappings: []ResolverMapping{},
	}
	usecase := []UsecaseMethod{}
	fieldMap := map[string]string{}
	allowlist := makeAllowlist()

	violations, drifts := Classify(schema, resolver, usecase, fieldMap, allowlist, noIfaceConfig())

	if len(violations) != 0 {
		t.Errorf("expected 0 violations for drift-only scenario, got %d", len(violations))
	}
	if len(drifts) != 1 {
		t.Fatalf("expected 1 drift, got %d: %v", len(drifts), drifts)
	}
	if drifts[0].Mutation != "updateRole" {
		t.Errorf("drift.Mutation = %q, want %q", drifts[0].Mutation, "updateRole")
	}
	if drifts[0].ResolverMethod != "" {
		t.Errorf("drift.ResolverMethod = %q, want empty for schema-side drift", drifts[0].ResolverMethod)
	}
}

func TestClassify_ResolverSideDrift_NoMutationField(t *testing.T) {
	t.Parallel()

	schema := []MutationReturn{}
	resolver := ResolverWalkResult{
		Mappings: []ResolverMapping{
			{
				MutationField:  "updateRole",
				ResolverMethod: "UpdateRole",
				UsecaseCalls: []UsecaseCall{
					{Selector: "AdminRoleUC", Method: "Update"},
				},
			},
		},
	}
	usecase := []UsecaseMethod{{ReceiverType: "*adminRoleUsecase", Method: "Update"}}
	fieldMap := map[string]string{"AdminRoleUC": "adminRoleUsecase"}
	allowlist := makeAllowlist()

	violations, drifts := Classify(schema, resolver, usecase, fieldMap, allowlist, noIfaceConfig())

	if len(violations) != 0 {
		t.Errorf("expected 0 violations for drift-only scenario, got %d", len(violations))
	}
	if len(drifts) != 1 {
		t.Fatalf("expected 1 drift, got %d: %v", len(drifts), drifts)
	}
	if drifts[0].ResolverMethod != "UpdateRole" {
		t.Errorf("drift.ResolverMethod = %q, want %q", drifts[0].ResolverMethod, "UpdateRole")
	}
	if drifts[0].Mutation != "" {
		t.Errorf("drift.Mutation = %q, want empty for resolver-side drift", drifts[0].Mutation)
	}
}

func TestClassify_InterfaceToImplResolution(t *testing.T) {
	t.Parallel()

	schema := []MutationReturn{
		{Field: "updateRole", ReturnType: "Role!", IsBare: true},
	}
	resolver := ResolverWalkResult{
		Mappings: []ResolverMapping{
			{
				MutationField:  "updateRole",
				ResolverMethod: "UpdateRole",
				UsecaseCalls: []UsecaseCall{
					{Selector: "AdminRoleUC", Method: "Update"},
				},
			},
		},
	}
	fieldMap := map[string]string{
		"AdminRoleUC": "AdminRoleUsecase",
	}
	usecase := []UsecaseMethod{
		{ReceiverType: "*adminRoleUsecase", Method: "Update", EmitsTypedError: true},
	}
	allowlist := makeAllowlist()
	cfg := ClassifierConfig{
		InterfaceToImpl: map[string]string{
			"AdminRoleUsecase": "adminRoleUsecase",
		},
	}

	violations, drifts := Classify(schema, resolver, usecase, fieldMap, allowlist, cfg)

	if len(drifts) != 0 {
		t.Errorf("expected 0 drifts, got %d", len(drifts))
	}
	if len(violations) != 1 {
		t.Fatalf("expected 1 violation via interface->impl resolution, got %d: %v", len(violations), violations)
	}
	if violations[0].Mutation != "updateRole" {
		t.Errorf("violation.Mutation = %q, want %q", violations[0].Mutation, "updateRole")
	}
}

func TestClassify_UnresolvableSelector_EmitsDrift(t *testing.T) {
	t.Parallel()

	schema := []MutationReturn{
		{Field: "frobnicate", ReturnType: "Role!", IsBare: true},
	}
	resolver := ResolverWalkResult{
		Mappings: []ResolverMapping{
			{
				MutationField:  "frobnicate",
				ResolverMethod: "Frobnicate",
				UsecaseCalls: []UsecaseCall{
					{Selector: "MysteryUC", Method: "DoIt"},
				},
			},
		},
	}
	usecase := []UsecaseMethod{}
	fieldMap := map[string]string{}
	allowlist := makeAllowlist()

	_, drifts := Classify(schema, resolver, usecase, fieldMap, allowlist, noIfaceConfig())

	if len(drifts) == 0 {
		t.Fatalf("expected at least one drift for unresolvable selector, got 0")
	}
	found := false
	for _, d := range drifts {
		if d.ResolverMethod == "Frobnicate" && strings.Contains(d.Description, "no corresponding usecase type found") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected a drift mentioning the unresolved selector; got drifts: %v", drifts)
	}
}

func TestClassify_ResolvableSelectorButMissingMethod_ReportsDrift(t *testing.T) {
	t.Parallel()

	checkMissingMethodDrift(t, MutationReturn{Field: "updateRole", ReturnType: "Role!", IsBare: true})
}

func TestClassify_MissingMethodDrift_AppliesToUnionReturningMutations(t *testing.T) {
	t.Parallel()
	checkMissingMethodDrift(t, MutationReturn{Field: "updateRole", ReturnType: "UpdateRoleResult!", IsBare: false})
}

func checkMissingMethodDrift(t *testing.T, mutation MutationReturn) {
	t.Helper()
	schema := []MutationReturn{mutation}
	resolver := ResolverWalkResult{
		Mappings: []ResolverMapping{
			{
				MutationField:  "updateRole",
				ResolverMethod: "UpdateRole",
				UsecaseCalls: []UsecaseCall{
					{Selector: "AdminRoleUC", Method: "MethodThatDoesNotExist"},
				},
			},
		},
	}
	usecase := []UsecaseMethod{
		{ReceiverType: "*adminRoleUsecase", Method: "Update", EmitsTypedError: true},
	}
	fieldMap := map[string]string{"AdminRoleUC": "adminRoleUsecase"}
	allowlist := makeAllowlist()

	_, drifts := Classify(schema, resolver, usecase, fieldMap, allowlist, noIfaceConfig())

	if len(drifts) != 1 || drifts[0].ResolverMethod != "UpdateRole" ||
		!strings.Contains(drifts[0].Description, "has no method 'MethodThatDoesNotExist'") ||
		strings.Contains(drifts[0].Description, "no corresponding usecase type found") {
		t.Fatalf("expected only a missing method drift for UpdateRole, got %v", drifts)
	}
}

func TestClassify_InterfaceFieldWithoutMapping_ReportsDrift(t *testing.T) {
	t.Parallel()

	schema := []MutationReturn{{Field: "deleteCards", ReturnType: "Boolean!", IsBare: true}}
	resolver := ResolverWalkResult{Mappings: []ResolverMapping{{
		MutationField: "deleteCards", ResolverMethod: "DeleteCards",
		UsecaseCalls: []UsecaseCall{{Selector: "CardUC", Method: "BulkDelete"}},
	}}}
	usecase := []UsecaseMethod{{ReceiverType: "*cardUsecase", Method: "BulkDelete"}}
	fieldMap := map[string]string{"CardUC": "CardUsecase"}
	cfg := ClassifierConfig{InterfaceToImpl: map[string]string{}}
	_, drifts := Classify(schema, resolver, usecase, fieldMap, nil, cfg)
	if len(drifts) != 1 || drifts[0].ResolverMethod != "DeleteCards" || !strings.Contains(drifts[0].Description, "usecase type 'CardUsecase' has no method 'BulkDelete'") {
		t.Fatalf("expected a missing method drift for DeleteCards, got %v", drifts)
	}

	cfg.InterfaceToImpl["CardUsecase"] = "cardUsecase"
	_, drifts = Classify(schema, resolver, usecase, fieldMap, nil, cfg)
	if len(drifts) != 0 {
		t.Errorf("expected no drift with mapping, got %v", drifts)
	}
}

func TestLoadAllowlist_BlankLinesAndComments(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "allowlist.txt")
	content := `# This is a comment line
# Another comment

updateRole    # inline comment
createRole

# section header
deleteRole
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp file: %v", err)
	}

	al, err := LoadAllowlist(path)
	if err != nil {
		t.Fatalf("LoadAllowlist: %v", err)
	}

	want := makeAllowlist("updateRole", "createRole", "deleteRole")
	if diff := cmp.Diff(want, al); diff != "" {
		t.Errorf("allowlist mismatch (-want +got):\n%s", diff)
	}
}

func TestLoadAllowlist_EmptyFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "allowlist.txt")
	if err := os.WriteFile(path, []byte(""), 0o644); err != nil {
		t.Fatalf("write temp file: %v", err)
	}

	al, err := LoadAllowlist(path)
	if err != nil {
		t.Fatalf("LoadAllowlist: %v", err)
	}
	if len(al) != 0 {
		t.Errorf("expected empty allowlist, got %d entries", len(al))
	}
}

func TestLoadAllowlist_NonExistentFile(t *testing.T) {
	t.Parallel()

	_, err := LoadAllowlist(filepath.Join(t.TempDir(), "does-not-exist.txt"))
	if err == nil {
		t.Fatal("LoadAllowlist: expected error for missing file, got nil")
	}
}

func TestLoadResolverFieldMap(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	resolverSrc := `package resolver

import "backend/internal/usecase"

type Resolver struct {
	CardUC      *usecase.CardUsecase
	AdminRoleUC usecase.AdminRoleUsecase
}
`
	path := filepath.Join(dir, "resolver.go")
	if err := os.WriteFile(path, []byte(resolverSrc), 0o644); err != nil {
		t.Fatalf("write resolver fixture: %v", err)
	}

	got, err := LoadResolverFieldMap(path)
	if err != nil {
		t.Fatalf("LoadResolverFieldMap: %v", err)
	}

	want := map[string]string{
		"CardUC":      "CardUsecase",
		"AdminRoleUC": "AdminRoleUsecase",
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("field map mismatch (-want +got):\n%s", diff)
	}
}

func TestAllowlistRotEntries_MutationRemovedFromSchema_IsRotten(t *testing.T) {
	t.Parallel()

	schema := []MutationReturn{
		{Field: "keepMe", ReturnType: "Thing!", IsBare: true},
	}
	resolver := ResolverWalkResult{
		Mappings: []ResolverMapping{
			{
				MutationField:  "keepMe",
				ResolverMethod: "KeepMe",
				UsecaseCalls:   nil,
			},
		},
	}
	usecase := []UsecaseMethod{}
	fieldMap := map[string]string{}
	allowlist := makeAllowlist("oldMutation")

	rotten := AllowlistRotEntries(schema, resolver, usecase, fieldMap, allowlist, noIfaceConfig())

	if len(rotten) != 1 {
		t.Fatalf("expected 1 rotten entry, got %d: %v", len(rotten), rotten)
	}
	if rotten[0] != "oldMutation" {
		t.Errorf("expected rotten entry %q, got %q", "oldMutation", rotten[0])
	}
}

func TestAllowlistRotEntries_ResolverMethodRemoved_IsRotten(t *testing.T) {
	t.Parallel()

	schema := []MutationReturn{
		{Field: "orphanedMut", ReturnType: "Role!", IsBare: true},
	}
	resolver := ResolverWalkResult{
		Mappings: []ResolverMapping{},
	}
	usecase := []UsecaseMethod{
		{ReceiverType: "*adminRoleUsecase", Method: "Update", EmitsTypedError: true},
	}
	fieldMap := map[string]string{"AdminRoleUC": "adminRoleUsecase"}
	allowlist := makeAllowlist("orphanedMut")

	rotten := AllowlistRotEntries(schema, resolver, usecase, fieldMap, allowlist, noIfaceConfig())

	if len(rotten) != 1 {
		t.Fatalf("expected 1 rotten entry, got %d: %v", len(rotten), rotten)
	}
	if rotten[0] != "orphanedMut" {
		t.Errorf("expected rotten entry %q, got %q", "orphanedMut", rotten[0])
	}
}
