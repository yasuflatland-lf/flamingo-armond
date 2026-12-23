package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func noIfaceConfig() ClassifierConfig { return ClassifierConfig{} }

func makeAllowlist(names ...string) Allowlist {
	al := make(Allowlist, len(names))
	for _, n := range names {
		al[n] = struct{}{}
	}
	return al
}

func TestClassify_SingleBareEmit_NoAllowlist_OneViolation(t *testing.T) {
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
	usecase := []UsecaseMethod{
		{ReceiverType: "*adminRoleUsecase", Method: "Update", EmitsTypedError: true},
	}
	fieldMap := map[string]string{
		"AdminRoleUC": "adminRoleUsecase",
	}
	allowlist := makeAllowlist()

	violations, drifts := Classify(schema, resolver, usecase, fieldMap, allowlist, noIfaceConfig())

	if len(drifts) != 0 {
		t.Errorf("expected 0 drifts, got %d: %v", len(drifts), drifts)
	}
	want := []Violation{
		{
			Mutation:       "updateRole",
			ReturnType:     "Role!",
			ResolverMethod: "UpdateRole",
			UsecaseTarget:  "AdminRoleUC.Update",
		},
	}
	if diff := cmp.Diff(want, violations); diff != "" {
		t.Errorf("violations mismatch (-want +got):\n%s", diff)
	}
}

func TestClassify_SingleBareEmit_InAllowlist_ZeroViolations(t *testing.T) {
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
	usecase := []UsecaseMethod{
		{ReceiverType: "*adminRoleUsecase", Method: "Update", EmitsTypedError: true},
	}
	fieldMap := map[string]string{"AdminRoleUC": "adminRoleUsecase"}
	allowlist := makeAllowlist("updateRole")

	violations, drifts := Classify(schema, resolver, usecase, fieldMap, allowlist, noIfaceConfig())

	if len(drifts) != 0 {
		t.Errorf("expected 0 drifts, got %d", len(drifts))
	}
	if len(violations) != 0 {
		t.Errorf("expected 0 violations (allowlisted), got %d: %v", len(violations), violations)
	}
}

func TestClassify_UnionReturn_ZeroViolations(t *testing.T) {
	t.Parallel()

	schema := []MutationReturn{
		{Field: "createCard", ReturnType: "CreateCardResult!", IsBare: false},
	}
	resolver := ResolverWalkResult{
		Mappings: []ResolverMapping{
			{
				MutationField:  "createCard",
				ResolverMethod: "CreateCard",
				UsecaseCalls: []UsecaseCall{
					{Selector: "CardUC", Method: "Create"},
				},
			},
		},
	}
	usecase := []UsecaseMethod{
		{ReceiverType: "*cardUsecase", Method: "Create", EmitsTypedError: true},
	}
	fieldMap := map[string]string{"CardUC": "cardUsecase"}
	allowlist := makeAllowlist()

	violations, drifts := Classify(schema, resolver, usecase, fieldMap, allowlist, noIfaceConfig())

	if len(drifts) != 0 {
		t.Errorf("expected 0 drifts, got %d", len(drifts))
	}
	if len(violations) != 0 {
		t.Errorf("expected 0 violations for union return, got %d: %v", len(violations), violations)
	}
}

func TestClassify_BareReturn_NoEmission_ZeroViolations(t *testing.T) {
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
	usecase := []UsecaseMethod{
		{ReceiverType: "*adminRoleUsecase", Method: "Update", EmitsTypedError: false},
	}
	fieldMap := map[string]string{"AdminRoleUC": "adminRoleUsecase"}
	allowlist := makeAllowlist()

	violations, drifts := Classify(schema, resolver, usecase, fieldMap, allowlist, noIfaceConfig())

	if len(drifts) != 0 {
		t.Errorf("expected 0 drifts, got %d", len(drifts))
	}
	if len(violations) != 0 {
		t.Errorf("expected 0 violations when usecase does not emit, got %d: %v", len(violations), violations)
	}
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

func TestClassify_MultiCallResolver_EmissionORAggregation(t *testing.T) {
	t.Parallel()

	schema := []MutationReturn{
		{Field: "handleSwipe", ReturnType: "Card!", IsBare: true},
	}
	resolver := ResolverWalkResult{
		Mappings: []ResolverMapping{
			{
				MutationField:  "handleSwipe",
				ResolverMethod: "HandleSwipe",
				UsecaseCalls: []UsecaseCall{
					{Selector: "CardgroupUC", Method: "Get"},
					{Selector: "CardUC", Method: "Create"},
				},
			},
		},
	}
	usecase := []UsecaseMethod{
		{ReceiverType: "*cardgroupUsecase", Method: "Get", EmitsTypedError: false},
		{ReceiverType: "*cardUsecase", Method: "Create", EmitsTypedError: true},
	}
	fieldMap := map[string]string{
		"CardgroupUC": "cardgroupUsecase",
		"CardUC":      "cardUsecase",
	}
	allowlist := makeAllowlist()

	violations, drifts := Classify(schema, resolver, usecase, fieldMap, allowlist, noIfaceConfig())

	if len(drifts) != 0 {
		t.Errorf("expected 0 drifts, got %d", len(drifts))
	}
	if len(violations) != 1 {
		t.Fatalf("expected 1 violation from OR-aggregation, got %d: %v", len(violations), violations)
	}
	if violations[0].Mutation != "handleSwipe" {
		t.Errorf("violation.Mutation = %q, want %q", violations[0].Mutation, "handleSwipe")
	}
}

func TestClassify_MultiCallResolver_EmissionORAggregation_ReverseDirection(t *testing.T) {
	t.Parallel()

	schema := []MutationReturn{
		{Field: "handleSwipe", ReturnType: "Card!", IsBare: true},
	}
	resolver := ResolverWalkResult{
		Mappings: []ResolverMapping{
			{
				MutationField:  "handleSwipe",
				ResolverMethod: "HandleSwipe",
				UsecaseCalls: []UsecaseCall{
					{Selector: "CardUC", Method: "Create"},
					{Selector: "CardgroupUC", Method: "Get"},
				},
			},
		},
	}
	usecase := []UsecaseMethod{
		{ReceiverType: "*cardUsecase", Method: "Create", EmitsTypedError: true},
		{ReceiverType: "*cardgroupUsecase", Method: "Get", EmitsTypedError: false},
	}
	fieldMap := map[string]string{
		"CardUC":      "cardUsecase",
		"CardgroupUC": "cardgroupUsecase",
	}
	allowlist := makeAllowlist()

	violations, drifts := Classify(schema, resolver, usecase, fieldMap, allowlist, noIfaceConfig())

	if len(drifts) != 0 {
		t.Errorf("expected 0 drifts, got %d", len(drifts))
	}
	if len(violations) != 1 {
		t.Fatalf("expected 1 violation from OR-aggregation, got %d: %v", len(violations), violations)
	}
	if violations[0].Mutation != "handleSwipe" {
		t.Errorf("violation.Mutation = %q, want %q", violations[0].Mutation, "handleSwipe")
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

func TestClassify_SortedOutput_Deterministic(t *testing.T) {
	t.Parallel()

	schema := []MutationReturn{
		{Field: "updateRole", ReturnType: "Role!", IsBare: true},
		{Field: "createRole", ReturnType: "Role!", IsBare: true},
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
			{
				MutationField:  "createRole",
				ResolverMethod: "CreateRole",
				UsecaseCalls: []UsecaseCall{
					{Selector: "AdminRoleUC", Method: "Create"},
				},
			},
		},
	}
	usecase := []UsecaseMethod{
		{ReceiverType: "*adminRoleUsecase", Method: "Update", EmitsTypedError: true},
		{ReceiverType: "*adminRoleUsecase", Method: "Create", EmitsTypedError: true},
	}
	fieldMap := map[string]string{"AdminRoleUC": "adminRoleUsecase"}
	allowlist := makeAllowlist()

	violations, _ := Classify(schema, resolver, usecase, fieldMap, allowlist, noIfaceConfig())

	if len(violations) != 2 {
		t.Fatalf("expected 2 violations, got %d", len(violations))
	}
	if violations[0].Mutation != "createRole" || violations[1].Mutation != "updateRole" {
		t.Errorf("violations not sorted: got [%s, %s]", violations[0].Mutation, violations[1].Mutation)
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

func TestLoadAllowlist_OnlyComments(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "allowlist.txt")
	content := "# comment one\n# comment two\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp file: %v", err)
	}

	al, err := LoadAllowlist(path)
	if err != nil {
		t.Fatalf("LoadAllowlist: %v", err)
	}
	if len(al) != 0 {
		t.Errorf("expected empty allowlist for comment-only file, got %d entries", len(al))
	}
}

func TestLoadAllowlist_InlineComment(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "allowlist.txt")
	content := "updateRole   # promoted later\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp file: %v", err)
	}

	al, err := LoadAllowlist(path)
	if err != nil {
		t.Fatalf("LoadAllowlist: %v", err)
	}
	if _, ok := al["updateRole"]; !ok {
		t.Errorf("expected 'updateRole' in allowlist after stripping inline comment")
	}
	if len(al) != 1 {
		t.Errorf("expected 1 entry, got %d", len(al))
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

func TestAllowlistRotEntries_PromotedMutation_IsRotten(t *testing.T) {
	t.Parallel()

	schema := []MutationReturn{
		{Field: "updateRole", ReturnType: "UpdateRoleResult!", IsBare: false},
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
	usecase := []UsecaseMethod{
		{ReceiverType: "*adminRoleUsecase", Method: "Update", EmitsTypedError: true},
	}
	fieldMap := map[string]string{"AdminRoleUC": "adminRoleUsecase"}
	allowlist := makeAllowlist("updateRole")

	rotten := AllowlistRotEntries(schema, resolver, usecase, fieldMap, allowlist, noIfaceConfig())

	if len(rotten) != 1 || rotten[0] != "updateRole" {
		t.Errorf("expected [\"updateRole\"] as rotten, got %v", rotten)
	}
}

func TestAllowlistRotEntries_StillViolating_NotRotten(t *testing.T) {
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
	usecase := []UsecaseMethod{
		{ReceiverType: "*adminRoleUsecase", Method: "Update", EmitsTypedError: true},
	}
	fieldMap := map[string]string{"AdminRoleUC": "adminRoleUsecase"}
	allowlist := makeAllowlist("updateRole")

	rotten := AllowlistRotEntries(schema, resolver, usecase, fieldMap, allowlist, noIfaceConfig())

	if len(rotten) != 0 {
		t.Errorf("expected no rotten entries, got %v", rotten)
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

func TestAllowlistRotEntries_UsecaseNoLongerEmits_IsRotten(t *testing.T) {
	t.Parallel()

	schema := []MutationReturn{
		{Field: "silentMut", ReturnType: "Role!", IsBare: true},
	}
	resolver := ResolverWalkResult{
		Mappings: []ResolverMapping{
			{
				MutationField:  "silentMut",
				ResolverMethod: "SilentMut",
				UsecaseCalls: []UsecaseCall{
					{Selector: "AdminRoleUC", Method: "Update"},
				},
			},
		},
	}
	usecase := []UsecaseMethod{
		{ReceiverType: "*adminRoleUsecase", Method: "Update", EmitsTypedError: false},
	}
	fieldMap := map[string]string{"AdminRoleUC": "adminRoleUsecase"}
	allowlist := makeAllowlist("silentMut")

	rotten := AllowlistRotEntries(schema, resolver, usecase, fieldMap, allowlist, noIfaceConfig())

	if len(rotten) != 1 {
		t.Fatalf("expected 1 rotten entry, got %d: %v", len(rotten), rotten)
	}
	if rotten[0] != "silentMut" {
		t.Errorf("expected rotten entry %q, got %q", "silentMut", rotten[0])
	}
}
