package main

import (
	"fmt"
	"go/ast"
	"go/token"
)

func analyzeFunction(info *functionInfo, pkg *packageData) {
	if info.Decl.Body == nil {
		return
	}
	env := functionEnv(info, pkg)
	writeSelectors := map[token.Pos]bool{}
	collectWrites(info, env, pkg, writeSelectors)
	collectReads(info, env, pkg, writeSelectors)
	collectCalls(info, env, pkg)
	collectUnresolved(info, env, pkg)
	collectUses(info, env, pkg)
}

// collectUses records the package-level identifiers of typstsource that the function references, syntactically: an
// identifier resolves to a declaration when it is not a local name, an import name or a selector's method name, and
// the declaration was collected from a file's top-level decls (methods by receiver type).
func collectUses(info *functionInfo, env map[string]typeInfo, pkg *packageData) {
	locals := localNames(info.Decl)
	skips := skippedIdents(info.Decl, pkg)
	if info.Decl.Recv != nil {
		for _, field := range info.Decl.Recv.List {
			inspectUses(field.Type, env, pkg, locals, skips, info)
		}
	}
	inspectUses(info.Decl.Type, env, pkg, locals, skips, info)
	if info.Decl.Body != nil {
		inspectUses(info.Decl.Body, env, pkg, locals, skips, info)
	}
}

func inspectUses(root ast.Node, env map[string]typeInfo, pkg *packageData, locals map[string]bool, skips map[*ast.Ident]bool, info *functionInfo) {
	if root == nil {
		return
	}
	ast.Inspect(root, func(node ast.Node) bool {
		switch value := node.(type) {
		case *ast.SelectorExpr:
			if key := methodUseKey(value, env, pkg); key != "" {
				info.Uses[key] = true
			}
		case *ast.Ident:
			if key := identUseKey(value, pkg, locals, skips); key != "" {
				info.Uses[key] = true
			}
		}
		return true
	})
}

// methodUseKey resolves a selector whose receiver type is known: its target must be a method on a non-exporter type.
// Exporter methods are the calls_out measure; the exporter's type and fields are the field map's subject, never a use
// of another unit's declaration. A selector whose receiver type does not resolve is not a use (unlike a call, a field
// of the same name must not be read as a method somewhere else).
func methodUseKey(selector *ast.SelectorExpr, env map[string]typeInfo, pkg *packageData) string {
	receiver := typeOfExpr(selector.X, env, pkg).baseName()
	if receiver == "" {
		return ""
	}
	key := receiver + "." + selector.Sel.Name
	target := pkg.methods[key]
	if target == nil || target.Receiver == pkg.exporter {
		return ""
	}
	return key
}

func identUseKey(ident *ast.Ident, pkg *packageData, locals map[string]bool, skips map[*ast.Ident]bool) string {
	if ident.Name == "_" || skips[ident] || locals[ident.Name] || pkg.importNames[ident.Name] {
		return ""
	}
	if _, ok := pkg.declFiles[ident.Name]; !ok {
		return ""
	}
	return ident.Name
}

// localNames collects every name the function declares: receiver, parameters, results and locals in the body, and
// field and parameter names of anonymous types. A shadowed package-level name is not counted as a use.
func localNames(decl *ast.FuncDecl) map[string]bool {
	locals := map[string]bool{}
	addFieldNames(locals, decl.Recv)
	addFieldNames(locals, decl.Type.Params)
	addFieldNames(locals, decl.Type.Results)
	if decl.Body == nil {
		return locals
	}
	ast.Inspect(decl.Body, func(node ast.Node) bool {
		switch value := node.(type) {
		case *ast.AssignStmt:
			if value.Tok == token.DEFINE {
				addIdentNames(locals, value.Lhs)
			}
		case *ast.RangeStmt:
			if value.Tok == token.DEFINE {
				addIdentName(locals, value.Key)
				addIdentName(locals, value.Value)
			}
		case *ast.DeclStmt:
			addDeclNames(locals, value)
		case *ast.FuncType:
			addFieldNames(locals, value.Params)
			addFieldNames(locals, value.Results)
		case *ast.StructType:
			addFieldNames(locals, value.Fields)
		case *ast.InterfaceType:
			addFieldNames(locals, value.Methods)
		case *ast.LabeledStmt:
			addIdentName(locals, value.Label)
		}
		return true
	})
	return locals
}

func addFieldNames(names map[string]bool, fields *ast.FieldList) {
	if fields == nil {
		return
	}
	for _, field := range fields.List {
		for _, name := range field.Names {
			if name.Name != "_" {
				names[name.Name] = true
			}
		}
	}
}

func addIdentNames(names map[string]bool, expressions []ast.Expr) {
	for _, expression := range expressions {
		addIdentName(names, expression)
	}
}

func addIdentName(names map[string]bool, expression ast.Expr) {
	ident, ok := expression.(*ast.Ident)
	if !ok || ident.Name == "_" {
		return
	}
	names[ident.Name] = true
}

func addDeclNames(names map[string]bool, statement *ast.DeclStmt) {
	gen, ok := statement.Decl.(*ast.GenDecl)
	if !ok {
		return
	}
	for _, spec := range gen.Specs {
		switch value := spec.(type) {
		case *ast.TypeSpec:
			names[value.Name.Name] = true
		case *ast.ValueSpec:
			for _, ident := range value.Names {
				if ident.Name != "_" {
					names[ident.Name] = true
				}
			}
		}
	}
}

// skippedIdents are identifiers that are not a name use: a selector's field or method name, and a struct composite
// literal's field key. A map literal's key is an expression and stays a possible use.
func skippedIdents(root ast.Node, pkg *packageData) map[*ast.Ident]bool {
	skips := map[*ast.Ident]bool{}
	ast.Inspect(root, func(node ast.Node) bool {
		switch value := node.(type) {
		case *ast.SelectorExpr:
			skips[value.Sel] = true
		case *ast.CompositeLit:
			skipStructKeys(skips, value, pkg)
		}
		return true
	})
	return skips
}

func skipStructKeys(skips map[*ast.Ident]bool, literal *ast.CompositeLit, pkg *packageData) {
	if !pkg.structTypes[typeInfoFromExpr(literal.Type).baseName()] {
		return
	}
	for _, element := range literal.Elts {
		keyValue, ok := element.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if ident, ok := keyValue.Key.(*ast.Ident); ok {
			skips[ident] = true
		}
	}
}

// collectFileUses records the uses of package-level identifiers by a file's var, const and type declarations.
func collectFileUses(pkg *packageData, item parsedFile) {
	skips := skippedIdents(item.file, pkg)
	env := map[string]typeInfo{}
	for _, decl := range item.file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || (gen.Tok != token.VAR && gen.Tok != token.CONST && gen.Tok != token.TYPE) {
			continue
		}
		for _, spec := range gen.Specs {
			collectSpecUses(pkg, item.name, spec, env, skips)
		}
	}
}

func collectSpecUses(pkg *packageData, file string, spec ast.Spec, env map[string]typeInfo, skips map[*ast.Ident]bool) {
	switch value := spec.(type) {
	case *ast.TypeSpec:
		inspectFileUses(pkg, file, file+":"+value.Name.Name, value.Type, env, skips)
	case *ast.ValueSpec:
		if len(value.Names) == 0 {
			return
		}
		caller := file + ":" + value.Names[0].Name
		inspectFileUses(pkg, file, caller, value.Type, env, skips)
		for _, expr := range value.Values {
			inspectFileUses(pkg, file, caller, expr, env, skips)
		}
	}
}

func inspectFileUses(pkg *packageData, file, caller string, root ast.Node, env map[string]typeInfo, skips map[*ast.Ident]bool) {
	if root == nil {
		return
	}
	locals := fieldNamesOf(root)
	ast.Inspect(root, func(node ast.Node) bool {
		switch value := node.(type) {
		case *ast.SelectorExpr:
			if key := methodUseKey(value, env, pkg); key != "" {
				pkg.fileUses = append(pkg.fileUses, fileUse{File: file, Caller: caller, Name: key})
			}
		case *ast.Ident:
			if key := identUseKey(value, pkg, locals, skips); key != "" {
				pkg.fileUses = append(pkg.fileUses, fileUse{File: file, Caller: caller, Name: key})
			}
		}
		return true
	})
}

// fieldNamesOf collects the field and parameter names declared inside an anonymous type, so they are not read as
// uses of a package-level identifier of the same name.
func fieldNamesOf(root ast.Node) map[string]bool {
	names := map[string]bool{}
	ast.Inspect(root, func(node ast.Node) bool {
		if fields, ok := node.(*ast.FieldList); ok {
			addFieldNames(names, fields)
		}
		return true
	})
	return names
}

func functionEnv(info *functionInfo, pkg *packageData) map[string]typeInfo {
	env := map[string]typeInfo{}
	if info.Receiver != "" {
		receiver, name, pointer := receiverDecl(info.Decl)
		if receiver != "" && name != "" && name != "_" {
			inner := typeInfo{Name: receiver}
			env[name] = inner
			if pointer {
				env[name] = typeInfo{Kind: "pointer", Elem: &inner}
			}
		}
	}
	addParamTypes(env, info.Decl.Type.Params)
	if info.Decl.Body == nil {
		return env
	}
	ast.Inspect(info.Decl.Body, func(node ast.Node) bool {
		switch statement := node.(type) {
		case *ast.DeclStmt:
			addVarSpecTypes(env, statement, pkg)
		case *ast.AssignStmt:
			addShortDeclTypes(env, statement, pkg)
		}
		return true
	})
	return env
}

func addParamTypes(env map[string]typeInfo, params *ast.FieldList) {
	if params == nil {
		return
	}
	for _, field := range params.List {
		typeValue := typeInfoFromExpr(field.Type)
		if typeValue.Name == "" && typeValue.Kind == "" {
			continue
		}
		for _, name := range field.Names {
			if name.Name != "_" {
				env[name.Name] = typeValue
			}
		}
	}
}

func addVarSpecTypes(env map[string]typeInfo, statement *ast.DeclStmt, pkg *packageData) {
	gen, ok := statement.Decl.(*ast.GenDecl)
	if !ok || gen.Tok != token.VAR {
		return
	}
	for _, spec := range gen.Specs {
		varSpec, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		explicit := typeInfoFromExpr(varSpec.Type)
		for index, name := range varSpec.Names {
			if name.Name == "_" {
				continue
			}
			typeValue := explicit
			if typeValue.Name == "" && typeValue.Kind == "" && len(varSpec.Names) == len(varSpec.Values) && index < len(varSpec.Values) {
				typeValue = typeOfExpr(varSpec.Values[index], env, pkg)
			}
			if typeValue.Name != "" || typeValue.Kind != "" {
				env[name.Name] = typeValue
			}
		}
	}
}

func addShortDeclTypes(env map[string]typeInfo, statement *ast.AssignStmt, pkg *packageData) {
	if statement.Tok != token.DEFINE || len(statement.Rhs) != len(statement.Lhs) {
		return
	}
	for index, left := range statement.Lhs {
		name, ok := left.(*ast.Ident)
		if !ok || name.Name == "_" {
			continue
		}
		typeValue := typeOfExpr(statement.Rhs[index], env, pkg)
		if typeValue.Name != "" || typeValue.Kind != "" {
			env[name.Name] = typeValue
		}
	}
}

func typeOfExpr(expr ast.Expr, env map[string]typeInfo, pkg *packageData) typeInfo {
	switch value := expr.(type) {
	case *ast.Ident:
		return env[value.Name]
	case *ast.ParenExpr:
		return typeOfExpr(value.X, env, pkg)
	case *ast.StarExpr:
		inner := typeOfExpr(value.X, env, pkg)
		if inner.Kind == "pointer" && inner.Elem != nil {
			return *inner.Elem
		}
		return inner
	case *ast.UnaryExpr:
		if value.Op == token.AND {
			inner := typeOfExpr(value.X, env, pkg)
			return typeInfo{Kind: "pointer", Elem: &inner}
		}
	case *ast.CompositeLit:
		return typeInfoFromExpr(value.Type)
	case *ast.SelectorExpr:
		return fieldTypeOf(typeOfExpr(value.X, env, pkg), value.Sel.Name, pkg)
	case *ast.CallExpr:
		return callReturnType(value, env, pkg)
	case *ast.IndexExpr:
		base := typeOfExpr(value.X, env, pkg)
		if base.Elem != nil && (base.Kind == "map" || base.Kind == "slice" || base.Kind == "array" || base.Kind == "pointer") {
			return *base.Elem
		}
	case *ast.IndexListExpr:
		return typeOfExpr(value.X, env, pkg)
	case *ast.SliceExpr:
		return typeOfExpr(value.X, env, pkg)
	case *ast.TypeAssertExpr:
		return typeInfoFromExpr(value.Type)
	}
	return typeInfo{}
}

func fieldTypeOf(base typeInfo, name string, pkg *packageData) typeInfo {
	for base.Kind == "pointer" && base.Elem != nil {
		base = *base.Elem
	}
	if base.Name == "" {
		return typeInfo{}
	}
	fields := pkg.typeFields[base.Name]
	if fields == nil {
		return typeInfo{}
	}
	return fields[name]
}

func isExporterType(value typeInfo, pkg *packageData) bool {
	return value.baseName() == pkg.exporter
}

func callReturnType(call *ast.CallExpr, env map[string]typeInfo, pkg *packageData) typeInfo {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		if fun.Name == "new" && len(call.Args) == 1 {
			inner := typeInfoFromExpr(call.Args[0])
			return typeInfo{Kind: "pointer", Elem: &inner}
		}
		if info, ok := pkg.topLevel[fun.Name]; ok {
			return pkg.returnTypes[info.Name]
		}
	case *ast.SelectorExpr:
		if key := resolveMethodSelector(fun, env, pkg); key != "" {
			return pkg.returnTypes[key]
		}
	}
	return typeInfo{}
}

func recordDelete(info *functionInfo, call *ast.CallExpr, env map[string]typeInfo, pkg *packageData) {
	name, ok := call.Fun.(*ast.Ident)
	if !ok || name.Name != "delete" || len(call.Args) < 1 {
		return
	}
	recordWrite(info, call.Args[0], env, pkg)
}

func recordMethodCallWrite(info *functionInfo, call *ast.CallExpr, env map[string]typeInfo, pkg *packageData, writeSelectors map[token.Pos]bool) {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	root, field := rootExporterField(selector.X, env, pkg)
	if field == "" {
		return
	}
	if !pkg.methodCallWrites(field, typeOfExpr(selector.X, env, pkg), selector.Sel.Name) {
		return
	}
	info.Writes[field] = true
	writeSelectors[root.Pos()] = true
}

func (pkg *packageData) methodCallWrites(field string, receiver typeInfo, method string) bool {
	fieldType := pkg.fields[field]
	if fieldType.aliasable() {
		return true
	}
	base := receiver.baseName()
	if base == "" {
		base = fieldType.baseName()
	}
	key := base + "." + method
	if _, ok := pkg.methods[key]; !ok {
		return true
	}
	return pkg.methodPointer[key]
}

func recordWrite(info *functionInfo, target ast.Expr, env map[string]typeInfo, pkg *packageData) {
	if _, field := rootExporterField(target, env, pkg); field != "" {
		info.Writes[field] = true
	}
}

func rootExporterField(expr ast.Expr, env map[string]typeInfo, pkg *packageData) (*ast.SelectorExpr, string) {
	switch value := expr.(type) {
	case *ast.ParenExpr:
		return rootExporterField(value.X, env, pkg)
	case *ast.StarExpr:
		return rootExporterField(value.X, env, pkg)
	case *ast.IndexExpr:
		return rootExporterField(value.X, env, pkg)
	case *ast.IndexListExpr:
		return rootExporterField(value.X, env, pkg)
	case *ast.SliceExpr:
		return rootExporterField(value.X, env, pkg)
	case *ast.TypeAssertExpr:
		return rootExporterField(value.X, env, pkg)
	case *ast.SelectorExpr:
		if isExporterType(typeOfExpr(value.X, env, pkg), pkg) {
			if _, ok := pkg.fields[value.Sel.Name]; ok {
				return value, value.Sel.Name
			}
		}
		return rootExporterField(value.X, env, pkg)
	}
	return nil, ""
}

func collectReads(info *functionInfo, env map[string]typeInfo, pkg *packageData, writeSelectors map[token.Pos]bool) {
	ast.Inspect(info.Decl.Body, func(node ast.Node) bool {
		selector, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if !isExporterType(typeOfExpr(selector.X, env, pkg), pkg) {
			return true
		}
		if _, ok := pkg.fields[selector.Sel.Name]; !ok {
			return true
		}
		if writeSelectors[selector.Pos()] {
			return true
		}
		info.Reads[selector.Sel.Name] = true
		return true
	})
}

func collectUnresolved(info *functionInfo, env map[string]typeInfo, pkg *packageData) {
	ast.Inspect(info.Decl.Body, func(node ast.Node) bool {
		selector, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if _, ok := pkg.fields[selector.Sel.Name]; !ok {
			return true
		}
		if isExporterType(typeOfExpr(selector.X, env, pkg), pkg) {
			return true
		}
		line := 0
		if pkg.fset != nil {
			line = pkg.fset.Position(selector.Pos()).Line
		}
		pkg.unresolved = append(pkg.unresolved, fmt.Sprintf("%s:%d", info.File, line))
		return true
	})
}

func collectCalls(info *functionInfo, env map[string]typeInfo, pkg *packageData) {
	ast.Inspect(info.Decl.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		if callee := resolveCallee(call, env, pkg); callee != "" {
			info.Calls[callee] = true
		}
		return true
	})
}

func resolveCallee(call *ast.CallExpr, env map[string]typeInfo, pkg *packageData) string {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		if info, ok := pkg.topLevel[fun.Name]; ok {
			return info.Name
		}
	case *ast.SelectorExpr:
		return resolveMethodSelector(fun, env, pkg)
	case *ast.IndexExpr:
		return resolveCallee(&ast.CallExpr{Fun: fun.X}, env, pkg)
	case *ast.IndexListExpr:
		return resolveCallee(&ast.CallExpr{Fun: fun.X}, env, pkg)
	}
	return ""
}

func resolveMethodSelector(selector *ast.SelectorExpr, env map[string]typeInfo, pkg *packageData) string {
	if receiver := typeOfExpr(selector.X, env, pkg).baseName(); receiver != "" {
		if info, ok := pkg.methods[receiver+"."+selector.Sel.Name]; ok {
			return info.Name
		}
	}
	if ident, ok := unparenIdent(selector.X); ok && pkg.importNames[ident] && env[ident].Name == "" && env[ident].Kind == "" {
		return ""
	}
	keys := pkg.methodsBySimple[selector.Sel.Name]
	if len(keys) == 1 {
		return keys[0]
	}
	return ""
}

func unparenIdent(expr ast.Expr) (string, bool) {
	for {
		paren, ok := expr.(*ast.ParenExpr)
		if !ok {
			break
		}
		expr = paren.X
	}
	ident, ok := expr.(*ast.Ident)
	if !ok {
		return "", false
	}
	return ident.Name, true
}

func addCallers(pkg *packageData) {
	for _, name := range sortedKeys(pkg.all) {
		info := pkg.all[name]
		for _, callee := range sortedKeys(info.Calls) {
			if target, ok := pkg.all[callee]; ok {
				target.CalledBy[info.Name] = true
			}
		}
	}
}
