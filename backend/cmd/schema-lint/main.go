package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Map every Resolver field type. Tests catch omissions and mutation calls expose them as drift.
var interfaceToImpl = map[string]string{
	"AdminUserUsecase":              "adminUserUsecase",
	"AdminRoleUsecase":              "adminRoleUsecase",
	"CardImportUsecase":             "cardImportUsecase",
	"LastViewedCardgroupUsecase":    "lastViewedCardgroupUsecase",
	"MasterCatalogUsecase":          "masterCatalogUsecase",
	"MasterCatalogImportUsecase":    "masterCatalogImportUsecase",
	"MasterCatalogAdminUsecase":     "masterCatalogAdminUsecase",
	"MasterCardUsecase":             "masterCardUsecase",
	"UserUsecase":                   "userUsecase",
	"CardgroupUsecase":              "cardgroupUsecase",
	"CardUsecase":                   "cardUsecase",
	"SwipeUsecase":                  "swipeUsecase",
	"UpdateLearnDisplayModeUsecase": "updateLearnDisplayModeUsecase",
	"UpdateNewCardRatioUsecase":     "updateNewCardRatioUsecase",
	"LearnUsecase":                  "learnUsecase",
	"StatsUsecase":                  "statsUsecase",
	"CEFRClassifier":                "CEFRUsecase",
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("schema-lint", flag.ContinueOnError)
	fs.SetOutput(stderr)

	mode := fs.String("mode", "error", "lint mode: 'error' (exit 1 on violations) or 'warn' (print but exit 0)")
	schemaPath := fs.String("schema", "../schema/*.graphql", "path, glob, or comma-list for GraphQL SDL files")
	resolverPath := fs.String("resolver", "graph/resolver/*.resolvers.go", "path, glob, or comma-list for generated resolver files")
	resolverStructPath := fs.String("resolver-struct", "graph/resolver/resolver.go", "path to resolver.go struct file")
	usecaseDir := fs.String("usecase", "internal/usecase", "path to usecase directory")
	allowlistPath := fs.String("allowlist", "cmd/schema-lint/allowlist.txt", "path to allowlist.txt")

	if err := fs.Parse(args); err != nil {
		// flag.ContinueOnError already printed the error.
		return 2
	}

	if *mode != "error" && *mode != "warn" {
		fmt.Fprintf(stderr, "schema-lint: -mode must be 'error' or 'warn', got %q\n", *mode)
		return 2
	}

	schemaPaths, err := expandPathList(*schemaPath)
	if err != nil {
		fmt.Fprintf(stderr, "schema-lint: schema path expansion failed: %v\n", err)
		return 2
	}
	schemaMutations, err := SchemaWalk(schemaPaths)
	if err != nil {
		fmt.Fprintf(stderr, "schema-lint: schema walk failed: %v\n", err)
		return 2
	}

	resolverPaths, err := expandPathList(*resolverPath)
	if err != nil {
		fmt.Fprintf(stderr, "schema-lint: resolver path expansion failed: %v\n", err)
		return 2
	}
	resolverResult, err := ResolverWalkFiles(resolverPaths)
	if err != nil {
		fmt.Fprintf(stderr, "schema-lint: resolver walk failed: %v\n", err)
		return 2
	}

	usecaseMethods, err := UsecaseWalk(*usecaseDir)
	if err != nil {
		fmt.Fprintf(stderr, "schema-lint: usecase walk failed: %v\n", err)
		return 2
	}

	fieldMap, err := LoadResolverFieldMap(*resolverStructPath)
	if err != nil {
		fmt.Fprintf(stderr, "schema-lint: resolver struct parse failed: %v\n", err)
		return 2
	}

	allowlist, err := LoadAllowlist(*allowlistPath)
	if err != nil {
		fmt.Fprintf(stderr, "schema-lint: allowlist load failed: %v\n", err)
		return 2
	}

	cfg := ClassifierConfig{InterfaceToImpl: interfaceToImpl}

	rotten := AllowlistRotEntries(schemaMutations, resolverResult, usecaseMethods, fieldMap, allowlist, cfg)
	for _, entry := range rotten {
		fmt.Fprintf(stderr, "allowlist-rot: %s is allowlisted but no longer violates; remove the entry\n", entry)
	}

	violations, drifts := Classify(schemaMutations, resolverResult, usecaseMethods, fieldMap, allowlist, cfg)

	for _, d := range drifts {
		fmt.Fprintf(stderr, "drift: %s\n", d.Description)
	}

	for _, v := range violations {
		fmt.Fprintf(stderr,
			"violation: %s returns bare '%s' but '%s' emits typed ucerr.* errors; "+
				"add to allowlist.txt or promote to a *Result union "+
				"(see backend/cmd/schema-lint/README.md)\n",
			v.Mutation, v.ReturnType, v.UsecaseTarget,
		)
	}

	if *mode == "warn" {
		return 0
	}

	if len(violations) > 0 || len(drifts) > 0 {
		return 1
	}
	fmt.Fprintf(stdout, "schema-lint: 0 violations, 0 drifts\n")
	return 0
}

func expandPathList(patterns string) ([]string, error) {
	parts := strings.Split(patterns, ",")
	seen := make(map[string]struct{}, len(parts))
	paths := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		var matches []string
		if hasGlobMeta(part) {
			globbed, err := filepath.Glob(part)
			if err != nil {
				return nil, fmt.Errorf("bad glob %q", part)
			}
			if len(globbed) == 0 {
				return nil, fmt.Errorf("glob %q matched no files", part)
			}
			matches = globbed
		} else {
			matches = []string{part}
		}

		for _, match := range matches {
			clean := filepath.Clean(match)
			if _, ok := seen[clean]; ok {
				continue
			}
			seen[clean] = struct{}{}
			paths = append(paths, clean)
		}
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no paths provided")
	}
	sort.Strings(paths)
	return paths, nil
}

func hasGlobMeta(path string) bool {
	return strings.ContainsAny(path, "*?[")
}
