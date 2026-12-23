package main

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"sort"
	"strings"

	"github.com/rotisserie/eris"
)

type Violation struct {
	Mutation       string
	ReturnType     string
	ResolverMethod string
	UsecaseTarget  string
}

type Drift struct {
	Mutation       string
	ResolverMethod string
	Description    string
}

type Allowlist map[string]struct{}

type ClassifierConfig struct {
	InterfaceToImpl map[string]string
}

func LoadAllowlist(path string) (Allowlist, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, eris.Wrapf(err, "classifier: open allowlist %s", path)
	}
	defer f.Close()

	al := make(Allowlist)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if idx := strings.Index(line, "#"); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		al[line] = struct{}{}
	}
	if err := scanner.Err(); err != nil {
		return nil, eris.Wrapf(err, "classifier: scan allowlist %s", path)
	}
	return al, nil
}

func LoadResolverFieldMap(resolverPath string) (map[string]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, resolverPath, nil, 0)
	if err != nil {
		return nil, eris.Wrapf(err, "classifier: parse resolver struct %s", resolverPath)
	}

	result := make(map[string]string)
	for _, decl := range f.Decls {
		genDecl, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range genDecl.Specs {
			typeSpec, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			if typeSpec.Name.Name != "Resolver" {
				continue
			}
			structType, ok := typeSpec.Type.(*ast.StructType)
			if !ok {
				continue
			}
			for _, field := range structType.Fields.List {
				if len(field.Names) == 0 {
					continue
				}
				fieldName := field.Names[0].Name
				typeName := extractTypeName(field.Type)
				if typeName != "" {
					result[fieldName] = typeName
				}
			}
		}
	}
	return result, nil
}

func extractTypeName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.StarExpr:
		return extractTypeName(t.X)
	case *ast.SelectorExpr:
		return t.Sel.Name
	case *ast.Ident:
		return t.Name
	}
	return ""
}

func Classify(
	schema []MutationReturn,
	resolver ResolverWalkResult,
	usecase []UsecaseMethod,
	resolverFieldToUsecaseType map[string]string,
	allowlist Allowlist,
	cfg ClassifierConfig,
) (violations []Violation, drifts []Drift) {
	resolverByMutation := make(map[string]ResolverMapping, len(resolver.Mappings))
	for _, m := range resolver.Mappings {
		resolverByMutation[m.MutationField] = m
	}

	schemaByMutation := make(map[string]MutationReturn, len(schema))
	for _, mr := range schema {
		schemaByMutation[mr.Field] = mr
	}

	usecaseByKey := make(map[string]UsecaseMethod, len(usecase))
	for _, um := range usecase {
		key := um.ReceiverType + ":" + um.Method
		usecaseByKey[key] = um
		stripped := strings.TrimPrefix(um.ReceiverType, "*")
		if stripped != um.ReceiverType {
			usecaseByKey[stripped+":"+um.Method] = um
		}
	}

	for _, mr := range schema {
		if _, found := resolverByMutation[mr.Field]; !found {
			drifts = append(drifts, Drift{
				Mutation:    mr.Field,
				Description: "mutation '" + mr.Field + "' has no resolver method",
			})
		}
	}

	for _, rm := range resolver.Mappings {
		if _, found := schemaByMutation[rm.MutationField]; !found {
			drifts = append(drifts, Drift{
				ResolverMethod: rm.ResolverMethod,
				Description:    "resolver method '" + rm.ResolverMethod + "' has no mutation field in schema",
			})
		}
	}

	// Unresolved selectors would otherwise silently disable emission detection.
	for _, rm := range resolver.Mappings {
		for _, c := range rm.UsecaseCalls {
			fieldType, ok := resolverFieldToUsecaseType[c.Selector]
			if !ok {
				drifts = append(drifts, Drift{
					ResolverMethod: rm.ResolverMethod,
					Description: fmt.Sprintf(
						"classifier: resolver method '%s' has usecase selector 'r.%s.%s' but no corresponding usecase type found (add to interfaceToImpl map?)",
						rm.ResolverMethod, c.Selector, c.Method,
					),
				})
				continue
			}
			implType := resolveImplType(fieldType, cfg.InterfaceToImpl)
			key := implType + ":" + c.Method
			if _, found := usecaseByKey["*"+key]; found {
				continue
			}
			if _, found := usecaseByKey[key]; found {
				continue
			}
			drifts = append(drifts, Drift{
				ResolverMethod: rm.ResolverMethod,
				Description: fmt.Sprintf(
					"classifier: resolver method '%s' calls 'r.%s.%s' but usecase type '%s' has no method '%s' (missing or wrong interfaceToImpl entry?)",
					rm.ResolverMethod, c.Selector, c.Method, implType, c.Method,
				),
			})
		}
	}

	for _, mr := range schema {
		if !mr.IsBare {
			continue
		}
		rm, found := resolverByMutation[mr.Field]
		if !found {
			continue
		}

		emits := false
		usecaseTarget := ""
		for _, c := range rm.UsecaseCalls {
			fieldType, ok := resolverFieldToUsecaseType[c.Selector]
			if !ok {
				continue
			}
			implType := resolveImplType(fieldType, cfg.InterfaceToImpl)

			for _, candidate := range []string{"*" + implType, implType} {
				key := candidate + ":" + c.Method
				if um, found := usecaseByKey[key]; found {
					if um.EmitsTypedError {
						emits = true
					}
					if usecaseTarget == "" {
						usecaseTarget = c.Selector + "." + c.Method
					}
					break
				}
			}
		}

		if !emits {
			continue
		}

		if _, allowlisted := allowlist[mr.Field]; allowlisted {
			continue
		}

		if usecaseTarget == "" && len(rm.UsecaseCalls) > 0 {
			usecaseTarget = rm.UsecaseCalls[0].Selector + "." + rm.UsecaseCalls[0].Method
		}

		violations = append(violations, Violation{
			Mutation:       mr.Field,
			ReturnType:     mr.ReturnType,
			ResolverMethod: rm.ResolverMethod,
			UsecaseTarget:  usecaseTarget,
		})
	}

	sort.Slice(violations, func(i, j int) bool {
		return violations[i].Mutation < violations[j].Mutation
	})

	sort.Slice(drifts, func(i, j int) bool {
		ki := drifts[i].Mutation + drifts[i].ResolverMethod
		kj := drifts[j].Mutation + drifts[j].ResolverMethod
		return ki < kj
	})

	return violations, drifts
}

func resolveImplType(typeName string, interfaceToImpl map[string]string) string {
	if interfaceToImpl == nil {
		return typeName
	}
	if impl, ok := interfaceToImpl[typeName]; ok {
		return impl
	}
	return typeName
}

func AllowlistRotEntries(
	schema []MutationReturn,
	resolver ResolverWalkResult,
	usecase []UsecaseMethod,
	resolverFieldToUsecaseType map[string]string,
	allowlist Allowlist,
	cfg ClassifierConfig,
) []string {
	schemaByMutation := make(map[string]MutationReturn, len(schema))
	for _, mr := range schema {
		schemaByMutation[mr.Field] = mr
	}

	resolverByMutation := make(map[string]ResolverMapping, len(resolver.Mappings))
	for _, m := range resolver.Mappings {
		resolverByMutation[m.MutationField] = m
	}

	usecaseByKey := make(map[string]UsecaseMethod, len(usecase))
	for _, um := range usecase {
		key := um.ReceiverType + ":" + um.Method
		usecaseByKey[key] = um
		stripped := strings.TrimPrefix(um.ReceiverType, "*")
		if stripped != um.ReceiverType {
			usecaseByKey[stripped+":"+um.Method] = um
		}
	}

	var rotten []string
	for entry := range allowlist {
		mr, inSchema := schemaByMutation[entry]
		if !inSchema {
			rotten = append(rotten, entry)
			continue
		}
		if !mr.IsBare {
			rotten = append(rotten, entry)
			continue
		}
		rm, inResolver := resolverByMutation[entry]
		if !inResolver {
			rotten = append(rotten, entry)
			continue
		}

		emits := false
		for _, c := range rm.UsecaseCalls {
			fieldType, ok := resolverFieldToUsecaseType[c.Selector]
			if !ok {
				continue
			}
			implType := resolveImplType(fieldType, cfg.InterfaceToImpl)
			for _, candidate := range []string{"*" + implType, implType} {
				key := candidate + ":" + c.Method
				if um, found := usecaseByKey[key]; found {
					if um.EmitsTypedError {
						emits = true
					}
					break
				}
			}
		}
		if !emits {
			rotten = append(rotten, entry)
		}
	}

	sort.Strings(rotten)
	return rotten
}
