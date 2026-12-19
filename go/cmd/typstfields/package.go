package main

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type typeInfo struct {
	Name string
	Kind string
	Elem *typeInfo
}

func (t typeInfo) baseName() string {
	switch t.Kind {
	case "pointer", "map", "slice", "array", "chan":
		if t.Elem != nil {
			return t.Elem.baseName()
		}
		return t.Name
	default:
		return t.Name
	}
}

func (t typeInfo) aliasable() bool {
	switch t.Kind {
	case "pointer", "map", "slice", "chan":
		return true
	default:
		return false
	}
}

func typeInfoFromExpr(expr ast.Expr) typeInfo {
	switch value := expr.(type) {
	case *ast.ParenExpr:
		return typeInfoFromExpr(value.X)
	case *ast.StarExpr:
		elem := typeInfoFromExpr(value.X)
		return typeInfo{Kind: "pointer", Elem: &elem}
	case *ast.ArrayType:
		kind := "slice"
		if value.Len != nil {
			kind = "array"
		}
		elem := typeInfoFromExpr(value.Elt)
		return typeInfo{Kind: kind, Elem: &elem}
	case *ast.MapType:
		elem := typeInfoFromExpr(value.Value)
		return typeInfo{Kind: "map", Elem: &elem}
	case *ast.ChanType:
		elem := typeInfoFromExpr(value.Value)
		return typeInfo{Kind: "chan", Elem: &elem}
	case *ast.FuncType:
		return typeInfo{Kind: "func"}
	case *ast.InterfaceType:
		return typeInfo{Kind: "interface"}
	case *ast.Ellipsis:
		elem := typeInfoFromExpr(value.Elt)
		return typeInfo{Kind: "slice", Elem: &elem}
	case *ast.Ident:
		return typeInfo{Name: value.Name}
	case *ast.SelectorExpr:
		prefix := ""
		if ident, ok := value.X.(*ast.Ident); ok {
			prefix = ident.Name + "."
		}
		return typeInfo{Name: prefix + value.Sel.Name}
	case *ast.IndexExpr:
		return typeInfoFromExpr(value.X)
	case *ast.IndexListExpr:
		return typeInfoFromExpr(value.X)
	default:
		return typeInfo{}
	}
}

type functionInfo struct {
	File     string
	Name     string
	Receiver string
	Decl     *ast.FuncDecl
	Reads    map[string]bool
	Writes   map[string]bool
	Calls    map[string]bool
	CalledBy map[string]bool
	Uses     map[string]bool
}

type packageData struct {
	exporter        string
	fields          map[string]typeInfo
	typeFields      map[string]map[string]typeInfo
	structTypes     map[string]bool
	topLevel        map[string]*functionInfo
	methods         map[string]*functionInfo
	all             map[string]*functionInfo
	methodsBySimple map[string][]string
	returnTypes     map[string]typeInfo
	methodPointer   map[string]bool
	importNames     map[string]bool
	declFiles       map[string]string
	fileUses        []fileUse
	receiverCounts  map[string]int
	fileNames       []string
	fileLines       map[string]int
	fset            *token.FileSet
	unresolved      []string
}

type parsedFile struct {
	name  string
	file  *ast.File
	lines int
}

// fileUse is a package-level identifier used by a file-level declaration (var, const or type), outside any function.
type fileUse struct {
	File   string
	Caller string
	Name   string
}

func analyze(sourceDir, unitsPath string) (*analysisResult, error) {
	pkg, err := parsePackage(sourceDir)
	if err != nil {
		return nil, err
	}
	for _, name := range sortedKeys(pkg.all) {
		analyzeFunction(pkg.all[name], pkg)
	}
	addCallers(pkg)
	config, err := loadUnits(unitsPath, sourceDir, pkg.fileNames)
	if err != nil {
		return nil, err
	}
	result := summarize(pkg, config)
	reach, err := analyzeHostReach(sourceDir, pkg)
	if err != nil {
		return nil, err
	}
	result.RendererMethods = reach.RendererMethods
	result.Subpackages = reach.Subpackages
	services, err := analyzeServices(sourceDir)
	if err != nil {
		return nil, err
	}
	result.Slots = services.Slots
	result.Services = services.Services
	return result, nil
}

func parsePackage(sourceDir string) (*packageData, error) {
	parsed, files, err := parseFiles(sourceDir)
	if err != nil {
		return nil, err
	}
	pkg := &packageData{
		typeFields:      map[string]map[string]typeInfo{},
		structTypes:     map[string]bool{},
		topLevel:        map[string]*functionInfo{},
		methods:         map[string]*functionInfo{},
		all:             map[string]*functionInfo{},
		methodsBySimple: map[string][]string{},
		returnTypes:     map[string]typeInfo{},
		methodPointer:   map[string]bool{},
		importNames:     map[string]bool{},
		declFiles:       map[string]string{},
		receiverCounts:  map[string]int{},
		fileLines:       map[string]int{},
		fset:            files,
	}
	for _, item := range parsed {
		pkg.fileNames = append(pkg.fileNames, item.name)
		pkg.fileLines[item.name] = item.lines
		collectTypes(pkg, item.file)
		collectImports(pkg, item.file)
		collectDeclarations(pkg, item.file, item.name)
	}
	for _, item := range parsed {
		if err := collectFunctions(pkg, item); err != nil {
			return nil, err
		}
	}
	if err := chooseExporter(pkg); err != nil {
		return nil, err
	}
	collectMethodDeclarations(pkg)
	for _, item := range parsed {
		collectFileUses(pkg, item)
	}
	return pkg, nil
}

func parseFiles(sourceDir string) ([]parsedFile, *token.FileSet, error) {
	entries, err := os.ReadDir(sourceDir)
	if err != nil {
		return nil, nil, fmt.Errorf("read source directory: %w", err)
	}
	fset := token.NewFileSet()
	var parsed []parsedFile
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		pathName := filepath.Join(sourceDir, name)
		content, readErr := os.ReadFile(pathName)
		if readErr != nil {
			return nil, nil, fmt.Errorf("read %s: %w", name, readErr)
		}
		file, parseErr := parser.ParseFile(fset, pathName, content, 0)
		if parseErr != nil {
			return nil, nil, fmt.Errorf("parse %s: %w", name, parseErr)
		}
		parsed = append(parsed, parsedFile{name: name, file: file, lines: lineCount(content)})
	}
	if len(parsed) == 0 {
		return nil, nil, fmt.Errorf("no Go source files in %s", sourceDir)
	}
	sort.Slice(parsed, func(i, j int) bool { return parsed[i].name < parsed[j].name })
	return parsed, fset, nil
}

func lineCount(content []byte) int {
	lines := bytes.Count(content, []byte("\n"))
	if len(content) > 0 && content[len(content)-1] != '\n' {
		lines++
	}
	return lines
}

func collectTypes(pkg *packageData, file *ast.File) {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			typeSpec, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			structType, ok := typeSpec.Type.(*ast.StructType)
			if !ok {
				continue
			}
			pkg.structTypes[typeSpec.Name.Name] = true
			pkg.typeFields[typeSpec.Name.Name] = structFieldTypes(structType)
		}
	}
}

func structFieldTypes(structType *ast.StructType) map[string]typeInfo {
	fields := map[string]typeInfo{}
	for _, field := range structType.Fields.List {
		fieldType := typeInfoFromExpr(field.Type)
		if len(field.Names) == 0 {
			if name := fieldType.baseName(); name != "" {
				fields[name] = fieldType
			}
			continue
		}
		for _, name := range field.Names {
			if name.Name != "_" {
				fields[name.Name] = fieldType
			}
		}
	}
	return fields
}

// collectDeclarations records every package-level name a file declares (functions, types, vars and consts), so a
// use of an identifier can be resolved syntactically to its declaring file. Methods are recorded by receiver.
func collectDeclarations(pkg *packageData, file *ast.File, name string) {
	for _, decl := range file.Decls {
		switch value := decl.(type) {
		case *ast.FuncDecl:
			if value.Recv != nil {
				continue
			}
			pkg.declFiles[value.Name.Name] = name
		case *ast.GenDecl:
			collectGenDeclNames(pkg, value, name)
		}
	}
}

func collectGenDeclNames(pkg *packageData, decl *ast.GenDecl, name string) {
	for _, spec := range decl.Specs {
		switch value := spec.(type) {
		case *ast.TypeSpec:
			pkg.declFiles[value.Name.Name] = name
		case *ast.ValueSpec:
			for _, ident := range value.Names {
				if ident.Name != "_" {
					pkg.declFiles[ident.Name] = name
				}
			}
		}
	}
}

// collectMethodDeclarations records the methods on non-exporter types as "Type.Method"; the exporter's own type and
// methods are the field map's subject (fields and calls_out), not a use of another unit's package-level name.
func collectMethodDeclarations(pkg *packageData) {
	delete(pkg.declFiles, pkg.exporter)
	for _, key := range sortedKeys(pkg.methods) {
		info := pkg.methods[key]
		if info.Receiver != pkg.exporter {
			pkg.declFiles[key] = info.File
		}
	}
}

func collectImports(pkg *packageData, file *ast.File) {
	for _, spec := range file.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		name := path.Base(importPath)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		if name != "_" && name != "." {
			pkg.importNames[name] = true
		}
	}
}

func collectFunctions(pkg *packageData, item parsedFile) error {
	for _, decl := range item.file.Decls {
		funcDecl, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		receiver, _, pointer := receiverDecl(funcDecl)
		key := funcDecl.Name.Name
		if receiver != "" {
			key = receiver + "." + funcDecl.Name.Name
		}
		if _, exists := pkg.all[key]; exists {
			return fmt.Errorf("duplicate function key %s", key)
		}
		info := &functionInfo{
			File: item.name, Name: key, Receiver: receiver, Decl: funcDecl,
			Reads: map[string]bool{}, Writes: map[string]bool{},
			Calls: map[string]bool{}, CalledBy: map[string]bool{}, Uses: map[string]bool{},
		}
		pkg.all[key] = info
		pkg.returnTypes[key] = resultTypeInfo(funcDecl.Type.Results)
		if receiver == "" {
			pkg.topLevel[funcDecl.Name.Name] = info
			continue
		}
		pkg.methods[key] = info
		pkg.methodPointer[key] = pointer
		pkg.methodsBySimple[funcDecl.Name.Name] = append(pkg.methodsBySimple[funcDecl.Name.Name], key)
		pkg.receiverCounts[receiver]++
	}
	return nil
}

func receiverDecl(decl *ast.FuncDecl) (string, string, bool) {
	if decl.Recv == nil || len(decl.Recv.List) == 0 {
		return "", "", false
	}
	field := decl.Recv.List[0]
	name := ""
	if len(field.Names) > 0 {
		name = field.Names[0].Name
	}
	receiver, pointer := receiverType(field.Type)
	return receiver, name, pointer
}

func receiverType(expr ast.Expr) (string, bool) {
	switch value := expr.(type) {
	case *ast.ParenExpr:
		return receiverType(value.X)
	case *ast.StarExpr:
		name, _ := receiverType(value.X)
		return name, true
	default:
		return typeInfoFromExpr(expr).baseName(), false
	}
}

func resultTypeInfo(results *ast.FieldList) typeInfo {
	if results == nil || len(results.List) != 1 {
		return typeInfo{}
	}
	field := results.List[0]
	if len(field.Names) > 1 {
		return typeInfo{}
	}
	return typeInfoFromExpr(field.Type)
}

func chooseExporter(pkg *packageData) error {
	best := ""
	bestCount := 0
	for _, name := range sortedKeys(pkg.receiverCounts) {
		count := pkg.receiverCounts[name]
		if count > bestCount || (count == bestCount && (best == "" || name < best)) {
			best, bestCount = name, count
		}
	}
	if best == "" {
		return errors.New("no methods found: cannot determine the exporter type")
	}
	if !pkg.structTypes[best] {
		return fmt.Errorf("exporter type %s is not a struct", best)
	}
	pkg.exporter = best
	pkg.fields = pkg.typeFields[best]
	if pkg.fields == nil {
		pkg.fields = map[string]typeInfo{}
	}
	return nil
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
