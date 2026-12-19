package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// rootPackage names the writer's top directory in the mutator package lists ("." is the other choice).
const rootPackage = "typstsource"

// slotInfo is one field of core.Ctx. A service slot's type is a struct declared in package core; Fields is that
// struct's field count (an embedded field counts 1). Other slots (interfaces, types of other packages, non-structs)
// are not services.
type slotInfo struct {
	Name    string
	Type    string
	Service bool
	Fields  int
}

// serviceInfo is a service slot with the pointer-receiver methods of its type that mutate it and the packages that
// call one of them, or write one of its fields, through the slot.
type serviceInfo struct {
	Slot     string
	Type     string
	Fields   int
	Mutating []string
	Packages []string
}

type servicesResult struct {
	Slots    []slotInfo
	Services []serviceInfo
}

// coreDecls is what package core declares that the service analysis needs.
type coreDecls struct {
	structs map[string]*ast.StructType
	methods map[string][]*ast.FuncDecl
	ctx     *ast.StructType
}

// analyzeServices reads the slots of core.Ctx and, for each service slot, who mutates the service. A package without
// a core directory has no slots.
func analyzeServices(sourceDir string) (*servicesResult, error) {
	decls, err := parseCoreDecls(filepath.Join(sourceDir, "core"))
	if err != nil {
		return nil, err
	}
	result := &servicesResult{}
	if decls.ctx == nil {
		return result, nil
	}
	result.Slots = ctxSlots(decls)
	for _, slot := range result.Slots {
		if slot.Service {
			result.Services = append(result.Services, serviceInfo{
				Slot: slot.Name, Type: slot.Type, Fields: slot.Fields, Mutating: mutatingMethods(decls.methods[slot.Type]),
			})
		}
	}
	if err := collectMutatorPackages(sourceDir, result.Services); err != nil {
		return nil, err
	}
	return result, nil
}

func parseCoreDecls(dir string) (coreDecls, error) {
	decls := coreDecls{structs: map[string]*ast.StructType{}, methods: map[string][]*ast.FuncDecl{}}
	files, err := parseGoDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return decls, nil
		}
		return decls, err
	}
	for _, file := range files {
		for _, decl := range file.Decls {
			switch value := decl.(type) {
			case *ast.GenDecl:
				decls.addTypes(value)
			case *ast.FuncDecl:
				decls.addMethod(value)
			}
		}
	}
	decls.ctx = decls.structs["Ctx"]
	return decls, nil
}

func (d *coreDecls) addTypes(decl *ast.GenDecl) {
	if decl.Tok != token.TYPE {
		return
	}
	for _, spec := range decl.Specs {
		typeSpec, ok := spec.(*ast.TypeSpec)
		if !ok {
			continue
		}
		if structType, ok := typeSpec.Type.(*ast.StructType); ok {
			d.structs[typeSpec.Name.Name] = structType
		}
	}
}

func (d *coreDecls) addMethod(decl *ast.FuncDecl) {
	receiver, receiverName, pointer := receiverDecl(decl)
	if receiver == "" || !pointer || receiverName == "" || receiverName == "_" || decl.Body == nil {
		return
	}
	d.methods[receiver] = append(d.methods[receiver], decl)
}

// parseGoDir parses the non-test Go files of one directory, in name order.
func parseGoDir(dir string) ([]*ast.File, error) {
	names, err := subpackageGoFiles(dir)
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	files := make([]*ast.File, 0, len(names))
	for _, name := range names {
		file, parseErr := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if parseErr != nil {
			return nil, fmt.Errorf("parse %s: %w", filepath.Join(dir, name), parseErr)
		}
		files = append(files, file)
	}
	return files, nil
}

func ctxSlots(decls coreDecls) []slotInfo {
	var slots []slotInfo
	for _, field := range decls.ctx.Fields.List {
		typeText := types.ExprString(field.Type)
		base := strings.TrimPrefix(typeText, "*")
		structType, service := decls.structs[base]
		for _, name := range slotNames(field) {
			slot := slotInfo{Name: name, Type: typeText, Service: service}
			if service {
				slot.Type = base
				slot.Fields = structFieldCount(structType)
			}
			slots = append(slots, slot)
		}
	}
	return slots
}

// slotNames is a field's names; an embedded field is named after its type.
func slotNames(field *ast.Field) []string {
	if len(field.Names) == 0 {
		return []string{embeddedName(field.Type)}
	}
	names := make([]string, 0, len(field.Names))
	for _, name := range field.Names {
		names = append(names, name.Name)
	}
	return names
}

func embeddedName(expr ast.Expr) string {
	switch value := expr.(type) {
	case *ast.StarExpr:
		return embeddedName(value.X)
	case *ast.SelectorExpr:
		return value.Sel.Name
	case *ast.Ident:
		return value.Name
	}
	return types.ExprString(expr)
}

func structFieldCount(structType *ast.StructType) int {
	count := 0
	for _, field := range structType.Fields.List {
		count += max(1, len(field.Names))
	}
	return count
}

// mutatingMethods are the pointer-receiver methods that assign to a receiver field, directly or by calling another
// mutating method of the type on the receiver (a fixpoint over the type's methods).
func mutatingMethods(decls []*ast.FuncDecl) []string {
	mutating := map[string]bool{}
	for changed := true; changed; {
		changed = false
		for _, decl := range decls {
			if !mutating[decl.Name.Name] && methodMutates(decl, mutating) {
				mutating[decl.Name.Name] = true
				changed = true
			}
		}
	}
	return sortedKeys(mutating)
}

func methodMutates(decl *ast.FuncDecl, mutating map[string]bool) bool {
	_, receiver, _ := receiverDecl(decl)
	found := false
	ast.Inspect(decl.Body, func(node ast.Node) bool {
		if found {
			return false
		}
		for _, target := range writeTargets(node) {
			if rootedAt(target, receiver) {
				found = true
			}
		}
		if call, ok := node.(*ast.CallExpr); ok && callsOn(call, receiver, mutating) {
			found = true
		}
		return !found
	})
	return found
}

// callsOn tells whether the call is recv.M(...) with M in methods.
func callsOn(call *ast.CallExpr, recv string, methods map[string]bool) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || !methods[selector.Sel.Name] {
		return false
	}
	ident, ok := selector.X.(*ast.Ident)
	return ok && ident.Name == recv
}

// writeTargets are the expressions a statement or call writes to: assignment and inc/dec operands and the first
// argument of delete and clear.
func writeTargets(node ast.Node) []ast.Expr {
	switch value := node.(type) {
	case *ast.AssignStmt:
		return value.Lhs
	case *ast.IncDecStmt:
		return []ast.Expr{value.X}
	case *ast.CallExpr:
		if ident, ok := value.Fun.(*ast.Ident); ok && (ident.Name == "delete" || ident.Name == "clear") && len(value.Args) > 0 {
			return value.Args[:1]
		}
	}
	return nil
}

// rootedAt tells whether the write target reaches below the identifier name: name.f, name.f[k], name.f.g, *name.
func rootedAt(target ast.Expr, name string) bool {
	applied := false
	for {
		switch value := target.(type) {
		case *ast.ParenExpr:
			target = value.X
		case *ast.StarExpr:
			target, applied = value.X, true
		case *ast.IndexExpr:
			target, applied = value.X, true
		case *ast.SelectorExpr:
			target, applied = value.X, true
		case *ast.Ident:
			return applied && value.Name == name
		default:
			return false
		}
	}
}

// collectMutatorPackages fills each service's Packages by scanning every directory under sourceDir.
func collectMutatorPackages(sourceDir string, services []serviceInfo) error {
	bySlot := make(map[string]*serviceInfo, len(services))
	for index := range services {
		bySlot[services[index].Slot] = &services[index]
	}
	dirs, err := packageDirs(sourceDir)
	if err != nil {
		return err
	}
	for _, dir := range dirs {
		files, parseErr := parseGoDir(dir)
		if parseErr != nil {
			return parseErr
		}
		name := packageName(sourceDir, dir)
		for _, file := range files {
			for _, slot := range mutatedSlots(file, bySlot) {
				bySlot[slot].Packages = appendUnique(bySlot[slot].Packages, name)
			}
		}
	}
	for index := range services {
		sort.Strings(services[index].Packages)
	}
	return nil
}

func packageName(sourceDir, dir string) string {
	rel, err := filepath.Rel(sourceDir, dir)
	if err != nil || rel == "." {
		return rootPackage
	}
	return filepath.ToSlash(rel)
}

// packageDirs are sourceDir and its sub-directories (testdata aside) that hold non-test Go files.
func packageDirs(sourceDir string) ([]string, error) {
	var dirs []string
	err := filepath.WalkDir(sourceDir, func(pathName string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() {
			return nil
		}
		if entry.Name() == "testdata" {
			return filepath.SkipDir
		}
		files, readErr := subpackageGoFiles(pathName)
		if readErr == nil && len(files) > 0 {
			dirs = append(dirs, pathName)
		}
		return readErr
	})
	if err != nil {
		return nil, fmt.Errorf("walk %s: %w", sourceDir, err)
	}
	return dirs, nil
}

// mutatedSlots are the service slots the file mutates: X.Slot.M(...) with M a mutating method of the service, or a
// write to X.Slot.field. It is syntactic: X is any expression, and a service reached through a local alias is missed.
func mutatedSlots(file *ast.File, services map[string]*serviceInfo) []string {
	var slots []string
	ast.Inspect(file, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok {
			if slot := mutatingCallSlot(call, services); slot != "" {
				slots = append(slots, slot)
			}
		}
		for _, target := range writeTargets(node) {
			if slot := writtenSlot(target, services); slot != "" {
				slots = append(slots, slot)
			}
		}
		return true
	})
	return slots
}

func mutatingCallSlot(call *ast.CallExpr, services map[string]*serviceInfo) string {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	inner, ok := selector.X.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	service := services[inner.Sel.Name]
	if service == nil {
		return ""
	}
	if slices.Contains(service.Mutating, selector.Sel.Name) {
		return inner.Sel.Name
	}
	return ""
}

// writtenSlot is the service slot a write target reaches into (X.Slot.field, X.Slot.field[k], ...), or "".
func writtenSlot(target ast.Expr, services map[string]*serviceInfo) string {
	for {
		switch value := target.(type) {
		case *ast.ParenExpr:
			target = value.X
		case *ast.StarExpr:
			target = value.X
		case *ast.IndexExpr:
			target = value.X
		case *ast.SelectorExpr:
			if inner, ok := value.X.(*ast.SelectorExpr); ok && services[inner.Sel.Name] != nil {
				return inner.Sel.Name
			}
			target = value.X
		default:
			return ""
		}
	}
}
