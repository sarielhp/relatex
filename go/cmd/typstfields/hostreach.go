package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type hostMethodSpec struct {
	Name        string
	HasEnvParam bool
}

type hostCore struct {
	methods    map[string]hostMethodSpec
	ctxForward map[string][]string
}

type hostMethodSummary struct {
	Name          string
	FieldsReached []string
	WritesReached []string
	HasEnvParam   bool
	EnvReached    bool
	EnvPath       []string
}

type subpackageSummary struct {
	Name                string
	RendererMethodsUsed []string
	FieldsReached       []string
}

type hostReachResult struct {
	RendererMethods []hostMethodSummary
	Subpackages     []subpackageSummary
}

func analyzeHostReach(sourceDir string, pkg *packageData) (*hostReachResult, error) {
	core, err := parseHostCore(sourceDir)
	if err != nil {
		return nil, err
	}
	methods := computeHostReach(pkg, core)
	fieldsByMethod := make(map[string]map[string]bool, len(methods))
	for _, method := range methods {
		fields := map[string]bool{}
		for _, field := range method.FieldsReached {
			fields[field] = true
		}
		fieldsByMethod[method.Name] = fields
	}
	subNames, err := listSubpackages(sourceDir)
	if err != nil {
		return nil, err
	}
	facts := factsFieldsBySubpackage(pkg, subNames)
	subpackages := make([]subpackageSummary, 0, len(subNames))
	for _, name := range subNames {
		used, scanErr := subpackageRendererMethods(sourceDir, name, core)
		if scanErr != nil {
			return nil, scanErr
		}
		fields := map[string]bool{}
		if name != "core" {
			for _, method := range used {
				for field := range fieldsByMethod[method] {
					fields[field] = true
				}
			}
			for field := range facts[name] {
				fields[field] = true
			}
		}
		subpackages = append(subpackages, subpackageSummary{
			Name: name, RendererMethodsUsed: used, FieldsReached: sortedKeys(fields),
		})
	}
	return &hostReachResult{RendererMethods: methods, Subpackages: subpackages}, nil
}

func parseHostCore(sourceDir string) (hostCore, error) {
	core := hostCore{methods: map[string]hostMethodSpec{}, ctxForward: map[string][]string{}}
	pathName := filepath.Join(sourceDir, "core", "core.go")
	content, err := os.ReadFile(pathName)
	if err != nil {
		if os.IsNotExist(err) {
			return core, nil
		}
		return core, fmt.Errorf("read %s: %w", pathName, err)
	}
	file, parseErr := parser.ParseFile(token.NewFileSet(), pathName, content, 0)
	if parseErr != nil {
		return core, fmt.Errorf("parse %s: %w", pathName, parseErr)
	}
	interfaces := map[string]*ast.InterfaceType{}
	for _, decl := range file.Decls {
		switch value := decl.(type) {
		case *ast.GenDecl:
			collectInterfaces(interfaces, value)
		case *ast.FuncDecl:
			if value.Recv == nil || value.Body == nil {
				continue
			}
			receiver, receiverName, _ := receiverDecl(value)
			if receiver == "Ctx" {
				parseCtxForward(&core, value, receiverName)
			}
		}
	}
	if host, ok := interfaces["Renderer"]; ok {
		if err := addRendererMethods(&core, interfaces, host, map[string]bool{"Renderer": true}); err != nil {
			return core, err
		}
	}
	return core, nil
}

// collectInterfaces records the file's interface types by name.
func collectInterfaces(interfaces map[string]*ast.InterfaceType, decl *ast.GenDecl) {
	if decl.Tok != token.TYPE {
		return
	}
	for _, spec := range decl.Specs {
		if typeSpec, ok := spec.(*ast.TypeSpec); ok {
			if iface, ok := typeSpec.Type.(*ast.InterfaceType); ok {
				interfaces[typeSpec.Name.Name] = iface
			}
		}
	}
}

// addRendererMethods adds an interface's methods to the Renderer method set, those of the interfaces it embeds included
// (a Renderer may be split into smaller interfaces). An embedded interface core.go does not declare is an error: skipping it
// would drop its methods from the ratchet unseen.
func addRendererMethods(core *hostCore, interfaces map[string]*ast.InterfaceType, iface *ast.InterfaceType, seen map[string]bool) error {
	if iface.Methods == nil {
		return nil
	}
	for _, field := range iface.Methods.List {
		if funcType, ok := field.Type.(*ast.FuncType); ok {
			for _, name := range field.Names {
				core.methods[name.Name] = hostMethodSpec{Name: name.Name, HasEnvParam: funcTypeHasEnvParam(funcType)}
			}
			continue
		}
		ident, ok := field.Type.(*ast.Ident)
		if !ok {
			return fmt.Errorf("core.Renderer embeds a %T, not an interface core/core.go declares", field.Type)
		}
		embedded, known := interfaces[ident.Name]
		if !known {
			return fmt.Errorf("core.Renderer embeds %s, which core/core.go does not declare as an interface", ident.Name)
		}
		if seen[ident.Name] {
			continue
		}
		seen[ident.Name] = true
		if err := addRendererMethods(core, interfaces, embedded, seen); err != nil {
			return err
		}
	}
	return nil
}

func funcTypeHasEnvParam(funcType *ast.FuncType) bool {
	if funcType.Params == nil {
		return false
	}
	for _, field := range funcType.Params.List {
		if isEnvType(field.Type) {
			return true
		}
	}
	return false
}

func isEnvType(expr ast.Expr) bool {
	for {
		paren, ok := expr.(*ast.ParenExpr)
		if !ok {
			break
		}
		expr = paren.X
	}
	switch value := expr.(type) {
	case *ast.Ident:
		return value.Name == "Env"
	case *ast.SelectorExpr:
		return value.Sel.Name == "Env"
	}
	return false
}

func parseCtxForward(core *hostCore, decl *ast.FuncDecl, receiverName string) {
	if receiverName == "" {
		return
	}
	ast.Inspect(decl.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		hostSelector, ok := selector.X.(*ast.SelectorExpr)
		if !ok || hostSelector.Sel.Name != "renderer" {
			return true
		}
		ident, ok := hostSelector.X.(*ast.Ident)
		if !ok || ident.Name != receiverName {
			return true
		}
		core.ctxForward[decl.Name.Name] = appendUnique(core.ctxForward[decl.Name.Name], selector.Sel.Name)
		return true
	})
}

func computeHostReach(pkg *packageData, core hostCore) []hostMethodSummary {
	names := sortedKeys(core.methods)
	methods := make([]hostMethodSummary, 0, len(names))
	for _, name := range names {
		spec := core.methods[name]
		summary := hostMethodSummary{Name: name, HasEnvParam: spec.HasEnvParam}
		start := hostReceiver + "." + name
		if pkg.all[start] != nil {
			fields, writes, envReached, envPath := reachClosure(pkg, start)
			summary.FieldsReached = sortedKeys(fields)
			summary.WritesReached = sortedKeys(writes)
			summary.EnvReached = envReached
			summary.EnvPath = envPath
		}
		methods = append(methods, summary)
	}
	return methods
}

func reachClosure(pkg *packageData, start string) (map[string]bool, map[string]bool, bool, []string) {
	fields := map[string]bool{}
	writes := map[string]bool{}
	visited := map[string]bool{}
	parent := map[string]string{}
	queue := []string{start}
	envReached := false
	var envPath []string
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if visited[current] {
			continue
		}
		visited[current] = true
		info := pkg.all[current]
		if info == nil {
			continue
		}
		addReachedFields(fields, writes, info)
		if !envReached && (info.Reads["env"] || info.Writes["env"]) {
			envReached = true
			envPath = callPath(parent, current)
		}
		queue = appendCallees(queue, info, pkg, visited, parent)
	}
	return fields, writes, envReached, envPath
}

func addReachedFields(fields, writes map[string]bool, info *functionInfo) {
	for field := range info.Reads {
		fields[field] = true
	}
	for field := range info.Writes {
		fields[field] = true
		writes[field] = true
	}
}

func appendCallees(queue []string, info *functionInfo, pkg *packageData, visited map[string]bool, parent map[string]string) []string {
	for _, callee := range sortedKeys(info.Calls) {
		if visited[callee] || pkg.all[callee] == nil {
			continue
		}
		if _, seen := parent[callee]; !seen {
			parent[callee] = info.Name
		}
		queue = append(queue, callee)
	}
	return queue
}

func callPath(parent map[string]string, target string) []string {
	pathNames := []string{target}
	for {
		previous, ok := parent[target]
		if !ok {
			break
		}
		pathNames = append([]string{previous}, pathNames...)
		target = previous
	}
	return pathNames
}

func listSubpackages(sourceDir string) ([]string, error) {
	entries, err := os.ReadDir(sourceDir)
	if err != nil {
		return nil, fmt.Errorf("read source directory: %w", err)
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == "testdata" {
			continue
		}
		files, readErr := subpackageGoFiles(filepath.Join(sourceDir, entry.Name()))
		if readErr != nil {
			return nil, readErr
		}
		if len(files) > 0 {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

func subpackageGoFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read sub-package %s: %w", dir, err)
	}
	var names []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

func subpackageRendererMethods(sourceDir, name string, core hostCore) ([]string, error) {
	dir := filepath.Join(sourceDir, name)
	files, err := subpackageGoFiles(dir)
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	fset := token.NewFileSet()
	for _, fileName := range files {
		pathName := filepath.Join(dir, fileName)
		content, readErr := os.ReadFile(pathName)
		if readErr != nil {
			return nil, fmt.Errorf("read %s: %w", pathName, readErr)
		}
		file, parseErr := parser.ParseFile(fset, pathName, content, 0)
		if parseErr != nil {
			return nil, fmt.Errorf("parse %s: %w", pathName, parseErr)
		}
		scanSubpackageFile(file, core, used)
	}
	return sortedKeys(used), nil
}

type subpackageScanner struct {
	core         hostCore
	coreAliases  map[string]bool
	returns      map[string]string
	structFields map[string]map[string]string
	used         map[string]bool
}

func scanSubpackageFile(file *ast.File, core hostCore, used map[string]bool) {
	scanner := subpackageScanner{
		core: core, coreAliases: coreImportAliases(file), returns: map[string]string{},
		structFields: map[string]map[string]string{}, used: used,
	}
	scanner.collectDeclTypes(file)
	for _, decl := range file.Decls {
		funcDecl, ok := decl.(*ast.FuncDecl)
		if !ok || funcDecl.Body == nil {
			continue
		}
		scanner.scanFunction(funcDecl)
	}
}

func coreImportAliases(file *ast.File) map[string]bool {
	aliases := map[string]bool{}
	for _, spec := range file.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil || path.Base(importPath) != "core" {
			continue
		}
		name := "core"
		if spec.Name != nil {
			name = spec.Name.Name
		}
		if name != "_" && name != "." {
			aliases[name] = true
		}
	}
	return aliases
}

func (s *subpackageScanner) collectDeclTypes(file *ast.File) {
	for _, decl := range file.Decls {
		switch value := decl.(type) {
		case *ast.GenDecl:
			s.collectTypeDecl(value)
		case *ast.FuncDecl:
			s.collectReturnType(value)
		}
	}
}

func (s *subpackageScanner) collectTypeDecl(decl *ast.GenDecl) {
	if decl.Tok != token.TYPE {
		return
	}
	for _, spec := range decl.Specs {
		typeSpec, ok := spec.(*ast.TypeSpec)
		if !ok {
			continue
		}
		structType, ok := typeSpec.Type.(*ast.StructType)
		if !ok || structType.Fields == nil {
			continue
		}
		s.structFields[typeSpec.Name.Name] = s.structFieldTypes(structType.Fields)
	}
}

func (s *subpackageScanner) structFieldTypes(fieldList *ast.FieldList) map[string]string {
	fields := map[string]string{}
	for _, field := range fieldList.List {
		typeName := s.typeNameFromExpr(field.Type)
		if typeName == "" {
			continue
		}
		for _, name := range field.Names {
			fields[name.Name] = typeName
		}
	}
	return fields
}

func (s *subpackageScanner) collectReturnType(decl *ast.FuncDecl) {
	key := decl.Name.Name
	if receiver, _, _ := receiverDecl(decl); receiver != "" {
		key = receiver + "." + decl.Name.Name
	}
	if typeName := resultTypeName(decl.Type.Results, s.typeNameFromExpr); typeName != "" {
		s.returns[key] = typeName
	}
}

func resultTypeName(results *ast.FieldList, typeName func(ast.Expr) string) string {
	if results == nil || len(results.List) != 1 {
		return ""
	}
	field := results.List[0]
	if len(field.Names) > 1 {
		return ""
	}
	return typeName(field.Type)
}

func (s *subpackageScanner) scanFunction(decl *ast.FuncDecl) {
	env := map[string]string{}
	if receiver, receiverName, _ := receiverDecl(decl); receiverName != "" {
		env[receiverName] = receiver
	}
	s.addParamTypes(env, decl.Type.Params)
	ast.Inspect(decl.Body, func(node ast.Node) bool {
		switch value := node.(type) {
		case *ast.DeclStmt:
			s.collectDeclLocals(env, value)
		case *ast.AssignStmt:
			s.collectAssignLocals(env, value)
		case *ast.FuncType:
			s.addParamTypes(env, value.Params)
		}
		return true
	})
	ast.Inspect(decl.Body, func(node ast.Node) bool {
		selector, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		method := selector.Sel.Name
		if _, isHost := s.core.methods[method]; isHost && s.isHostExpr(selector.X, env) {
			s.used[method] = true
			return true
		}
		if forwarded, ok := s.core.ctxForward[method]; ok && s.isCtxExpr(selector.X, env) {
			for _, hostMethod := range forwarded {
				if _, isHost := s.core.methods[hostMethod]; isHost {
					s.used[hostMethod] = true
				}
			}
		}
		return true
	})
}

func (s *subpackageScanner) addParamTypes(env map[string]string, params *ast.FieldList) {
	if params == nil {
		return
	}
	for _, field := range params.List {
		typeName := s.typeNameFromExpr(field.Type)
		for _, name := range field.Names {
			if name.Name != "_" {
				env[name.Name] = typeName
			}
		}
	}
}

func (s *subpackageScanner) collectDeclLocals(env map[string]string, statement *ast.DeclStmt) {
	gen, ok := statement.Decl.(*ast.GenDecl)
	if !ok || gen.Tok != token.VAR {
		return
	}
	for _, spec := range gen.Specs {
		varSpec, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		explicit := ""
		if varSpec.Type != nil {
			explicit = s.typeNameFromExpr(varSpec.Type)
		}
		for index, name := range varSpec.Names {
			if name.Name == "_" {
				continue
			}
			typeName := explicit
			if typeName == "" && len(varSpec.Names) == len(varSpec.Values) && index < len(varSpec.Values) {
				typeName = s.typeNameOfExpr(varSpec.Values[index], env)
			}
			if typeName != "" {
				env[name.Name] = typeName
			}
		}
	}
}

func (s *subpackageScanner) collectAssignLocals(env map[string]string, statement *ast.AssignStmt) {
	if len(statement.Lhs) != len(statement.Rhs) {
		return
	}
	for index, left := range statement.Lhs {
		ident, ok := left.(*ast.Ident)
		if !ok || ident.Name == "_" {
			continue
		}
		if typeName := s.typeNameOfExpr(statement.Rhs[index], env); typeName != "" {
			env[ident.Name] = typeName
		}
	}
}

func (s *subpackageScanner) typeNameFromExpr(expr ast.Expr) string {
	switch value := expr.(type) {
	case *ast.ParenExpr:
		return s.typeNameFromExpr(value.X)
	case *ast.StarExpr:
		return s.typeNameFromExpr(value.X)
	case *ast.ArrayType:
		return s.typeNameFromExpr(value.Elt)
	case *ast.MapType:
		return s.typeNameFromExpr(value.Value)
	case *ast.ChanType:
		return s.typeNameFromExpr(value.Value)
	case *ast.Ellipsis:
		return s.typeNameFromExpr(value.Elt)
	case *ast.IndexExpr:
		return s.typeNameFromExpr(value.X)
	case *ast.IndexListExpr:
		return s.typeNameFromExpr(value.X)
	case *ast.Ident:
		return value.Name
	case *ast.SelectorExpr:
		if ident, ok := value.X.(*ast.Ident); ok && s.coreAliases[ident.Name] {
			return value.Sel.Name
		}
	}
	return ""
}

func (s *subpackageScanner) typeNameOfExpr(expr ast.Expr, env map[string]string) string {
	switch value := expr.(type) {
	case *ast.Ident:
		if typeName, ok := env[value.Name]; ok {
			return typeName
		}
		return s.returns[value.Name]
	case *ast.ParenExpr:
		return s.typeNameOfExpr(value.X, env)
	case *ast.StarExpr:
		return s.typeNameOfExpr(value.X, env)
	case *ast.UnaryExpr:
		if value.Op == token.AND {
			return s.typeNameOfExpr(value.X, env)
		}
	case *ast.CompositeLit:
		return s.typeNameFromExpr(value.Type)
	case *ast.IndexExpr:
		return s.typeNameOfExpr(value.X, env)
	case *ast.IndexListExpr:
		return s.typeNameOfExpr(value.X, env)
	case *ast.SliceExpr:
		return s.typeNameOfExpr(value.X, env)
	case *ast.CallExpr:
		return s.callTypeName(value, env)
	case *ast.SelectorExpr:
		return s.selectorTypeName(value, env)
	case *ast.TypeAssertExpr:
		return s.typeNameFromExpr(value.Type)
	}
	return ""
}

func (s *subpackageScanner) callTypeName(call *ast.CallExpr, env map[string]string) string {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		return s.returns[fun.Name]
	case *ast.SelectorExpr:
		return s.selectorCallTypeName(fun, env)
	}
	return ""
}

func (s *subpackageScanner) selectorCallTypeName(fun *ast.SelectorExpr, env map[string]string) string {
	if fun.Sel.Name == "Renderer" && s.isCtxExpr(fun.X, env) {
		return "Renderer"
	}
	if receiver := s.typeNameOfExpr(fun.X, env); receiver != "" {
		if typeName := s.returns[receiver+"."+fun.Sel.Name]; typeName != "" {
			return typeName
		}
	}
	return s.returns[fun.Sel.Name]
}

func (s *subpackageScanner) selectorTypeName(selector *ast.SelectorExpr, env map[string]string) string {
	base := s.typeNameOfExpr(selector.X, env)
	if base == "" {
		return ""
	}
	return s.structFields[base][selector.Sel.Name]
}

func (s *subpackageScanner) isHostExpr(expr ast.Expr, env map[string]string) bool {
	switch value := expr.(type) {
	case *ast.ParenExpr:
		return s.isHostExpr(value.X, env)
	case *ast.StarExpr:
		return s.isHostExpr(value.X, env)
	case *ast.UnaryExpr:
		if value.Op == token.AND {
			return s.isHostExpr(value.X, env)
		}
	case *ast.SelectorExpr:
		if value.Sel.Name == "renderer" {
			return true
		}
	case *ast.CallExpr:
		if selector, ok := value.Fun.(*ast.SelectorExpr); ok && selector.Sel.Name == "Renderer" && s.isCtxExpr(selector.X, env) {
			return true
		}
	}
	return s.typeNameOfExpr(expr, env) == "Renderer"
}

func (s *subpackageScanner) isCtxExpr(expr ast.Expr, env map[string]string) bool {
	switch value := expr.(type) {
	case *ast.ParenExpr:
		return s.isCtxExpr(value.X, env)
	case *ast.StarExpr:
		return s.isCtxExpr(value.X, env)
	case *ast.UnaryExpr:
		if value.Op == token.AND {
			return s.isCtxExpr(value.X, env)
		}
	}
	return s.typeNameOfExpr(expr, env) == "Ctx"
}

func factsFieldsBySubpackage(pkg *packageData, subNames []string) map[string]map[string]bool {
	sorted := append([]string(nil), subNames...)
	sort.Slice(sorted, func(i, j int) bool {
		if len(sorted[i]) != len(sorted[j]) {
			return len(sorted[i]) > len(sorted[j])
		}
		return sorted[i] < sorted[j]
	})
	result := map[string]map[string]bool{}
	for _, info := range pkg.all {
		funcName := info.Decl.Name.Name
		for _, subName := range sorted {
			if subName == "core" || !hasSubpackagePrefix(funcName, subName) {
				continue
			}
			if result[subName] == nil {
				result[subName] = map[string]bool{}
			}
			for field := range info.Reads {
				result[subName][field] = true
			}
			for field := range info.Writes {
				result[subName][field] = true
			}
			break
		}
	}
	return result
}

func hasSubpackagePrefix(name, subName string) bool {
	if len(name) <= len(subName) || !strings.HasPrefix(name, subName) {
		return false
	}
	return unicode.IsUpper(rune(name[len(subName)]))
}

func appendUnique(items []string, item string) []string {
	if slices.Contains(items, item) {
		return items
	}
	return append(items, item)
}
