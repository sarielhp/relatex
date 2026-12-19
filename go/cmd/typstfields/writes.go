package main

import (
	"go/ast"
	"go/token"
)

// readOnlyStdlibCalls are standard-library calls that inspect their arguments without mutating them. A field passed
// here is a read, not a write; mutators such as sort.Strings, slices.Sort, append and copy stay out of the table.
var readOnlyStdlibCalls = map[string]string{
	"slices.Contains":    "scans a slice for a value",
	"slices.Index":       "scans a slice for a value's index",
	"slices.Equal":       "compares two slices element by element",
	"maps.Keys":          "iterates a map's keys",
	"maps.Values":        "iterates a map's values",
	"strings.Join":       "copies slice elements into a new string",
	"len":                "reads a value's length",
	"cap":                "reads a slice's or channel's capacity",
	"sort.SearchStrings": "binary-searches a sorted slice for a string",
}

func collectWrites(info *functionInfo, env map[string]typeInfo, pkg *packageData, writeSelectors map[token.Pos]bool) {
	aliases := localFieldAliases(info.Decl.Body, env, pkg)
	ast.Inspect(info.Decl.Body, func(node ast.Node) bool {
		switch statement := node.(type) {
		case *ast.AssignStmt:
			recordAssignment(info, statement, env, pkg)
			for _, left := range statement.Lhs {
				recordAliasTargetWrite(info, left, aliases, false)
			}
		case *ast.IncDecStmt:
			recordWrite(info, statement.X, env, pkg)
			recordAliasTargetWrite(info, statement.X, aliases, true)
		case *ast.UnaryExpr:
			if statement.Op == token.AND {
				recordWrite(info, statement.X, env, pkg)
				recordAliasTargetWrite(info, statement.X, aliases, true)
			}
		case *ast.CallExpr:
			recordDelete(info, statement, env, pkg)
			recordMethodCallWrite(info, statement, env, pkg, writeSelectors)
			recordLocalMethodCallWrite(info, statement, env, pkg, aliases)
			recordCallWrites(info, statement, env, pkg, aliases)
		}
		return true
	})
}

func recordAssignment(info *functionInfo, statement *ast.AssignStmt, env map[string]typeInfo, pkg *packageData) {
	if statement.Tok == token.DEFINE {
		return
	}
	for _, left := range statement.Lhs {
		recordWrite(info, left, env, pkg)
	}
}

// localFieldAliases maps each local bound from an aliasable exporter field (a map/slice/pointer/chan/struct with one,
// or an index into one) to that field. The binding itself is a read; only a later write through the local counts.
func localFieldAliases(body *ast.BlockStmt, env map[string]typeInfo, pkg *packageData) map[string]map[string]bool {
	aliases := map[string]map[string]bool{}
	ast.Inspect(body, func(node ast.Node) bool {
		switch statement := node.(type) {
		case *ast.AssignStmt:
			bindAliases(aliases, statement.Lhs, statement.Rhs, env, pkg)
		case *ast.DeclStmt:
			bindDeclAliases(aliases, statement, env, pkg)
		}
		return true
	})
	return aliases
}

func bindAliases(aliases map[string]map[string]bool, left, right []ast.Expr, env map[string]typeInfo, pkg *packageData) {
	if len(left) == len(right) {
		for index := range left {
			bindAlias(aliases, left[index], right[index], env, pkg)
		}
	} else if len(right) == 1 && len(left) == 2 {
		bindAlias(aliases, left[0], right[0], env, pkg)
	}
}

func bindDeclAliases(aliases map[string]map[string]bool, statement *ast.DeclStmt, env map[string]typeInfo, pkg *packageData) {
	gen, ok := statement.Decl.(*ast.GenDecl)
	if !ok || gen.Tok != token.VAR {
		return
	}
	for _, spec := range gen.Specs {
		varSpec, ok := spec.(*ast.ValueSpec)
		if !ok || len(varSpec.Names) == 0 {
			continue
		}
		if len(varSpec.Names) == len(varSpec.Values) {
			for index, name := range varSpec.Names {
				bindAliasIdent(aliases, name, varSpec.Values[index], env, pkg)
			}
		} else if len(varSpec.Values) == 1 {
			bindAliasIdent(aliases, varSpec.Names[0], varSpec.Values[0], env, pkg)
		}
	}
}

func bindAlias(aliases map[string]map[string]bool, left, right ast.Expr, env map[string]typeInfo, pkg *packageData) {
	if ident, ok := left.(*ast.Ident); ok {
		bindAliasIdent(aliases, ident, right, env, pkg)
	}
}

func bindAliasIdent(aliases map[string]map[string]bool, left *ast.Ident, right ast.Expr, env map[string]typeInfo, pkg *packageData) {
	if left.Name == "_" {
		return
	}
	for field := range aliasSourceFields(right, env, pkg, aliases) {
		if aliases[left.Name] == nil {
			aliases[left.Name] = map[string]bool{}
		}
		aliases[left.Name][field] = true
	}
}

func aliasSourceFields(expr ast.Expr, env map[string]typeInfo, pkg *packageData, aliases map[string]map[string]bool) map[string]bool {
	if name, ok := unparenIdent(expr); ok {
		return aliases[name]
	}
	_, field := rootExporterField(expr, env, pkg)
	if field == "" {
		return nil
	}
	valueType := typeOfExpr(expr, env, pkg)
	if valueType.Name == "" && valueType.Kind == "" {
		valueType = pkg.fields[field]
	}
	if aliasableValue(valueType, pkg) {
		return map[string]bool{field: true}
	}
	return nil
}

// aliasableValue reports whether a value can share mutable state with its exporter field: a map, slice,
// pointer or channel, or a struct with such a field. Scalars such as strings, ints and bools are copies.
func aliasableValue(value typeInfo, pkg *packageData) bool {
	return aliasableSeen(value, pkg, map[string]bool{})
}

func aliasableSeen(value typeInfo, pkg *packageData, seen map[string]bool) bool {
	if value.Kind == "pointer" || value.Kind == "map" || value.Kind == "slice" || value.Kind == "chan" {
		return true
	}
	if value.Name == "" || !pkg.structTypes[value.Name] || seen[value.Name] {
		return false
	}
	seen[value.Name] = true
	for _, field := range pkg.typeFields[value.Name] {
		if aliasableSeen(field, pkg, seen) {
			return true
		}
	}
	return false
}

func recordAliasTargetWrite(info *functionInfo, target ast.Expr, aliases map[string]map[string]bool, allowPlain bool) {
	name, ok := rootLocalAlias(target)
	if !ok || (!allowPlain && isPlainLocal(target)) {
		return
	}
	for field := range aliases[name] {
		info.Writes[field] = true
	}
}

func isPlainLocal(expr ast.Expr) bool {
	_, ok := unparenIdent(expr)
	return ok
}

func rootLocalAlias(expr ast.Expr) (string, bool) {
	for {
		switch value := expr.(type) {
		case *ast.Ident:
			return value.Name, true
		case *ast.ParenExpr:
			expr = value.X
		case *ast.StarExpr:
			expr = value.X
		case *ast.IndexExpr:
			expr = value.X
		case *ast.IndexListExpr:
			expr = value.X
		case *ast.SliceExpr:
			expr = value.X
		case *ast.SelectorExpr:
			expr = value.X
		case *ast.TypeAssertExpr:
			expr = value.X
		default:
			return "", false
		}
	}
}

func recordLocalMethodCallWrite(info *functionInfo, call *ast.CallExpr, env map[string]typeInfo, pkg *packageData, aliases map[string]map[string]bool) {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	name, ok := rootLocalAlias(selector.X)
	if !ok || len(aliases[name]) == 0 {
		return
	}
	base := typeOfExpr(selector.X, env, pkg).baseName()
	if base != "" {
		if _, known := pkg.methods[base+"."+selector.Sel.Name]; known && !pkg.methodPointer[base+"."+selector.Sel.Name] {
			return
		}
	}
	for field := range aliases[name] {
		info.Writes[field] = true
	}
}

func recordCallWrites(info *functionInfo, call *ast.CallExpr, env map[string]typeInfo, pkg *packageData, aliases map[string]map[string]bool) {
	if readOnlyStdlibCall(call, pkg) {
		return
	}
	if ident, ok := call.Fun.(*ast.Ident); ok {
		switch ident.Name {
		case "append", "copy", "delete", "clear":
			if len(call.Args) > 0 {
				recordCallArgumentWrite(info, call.Args[0], env, pkg, aliases)
			}
			return
		}
	}
	for _, arg := range call.Args {
		recordCallArgumentWrite(info, arg, env, pkg, aliases)
	}
}

func readOnlyStdlibCall(call *ast.CallExpr, pkg *packageData) bool {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		_, ok := readOnlyStdlibCalls[fun.Name]
		return ok && pkg.topLevel[fun.Name] == nil
	case *ast.SelectorExpr:
		ident, ok := fun.X.(*ast.Ident)
		if !ok || !pkg.importNames[ident.Name] {
			return false
		}
		_, ok = readOnlyStdlibCalls[ident.Name+"."+fun.Sel.Name]
		return ok
	}
	return false
}

func recordCallArgumentWrite(info *functionInfo, arg ast.Expr, env map[string]typeInfo, pkg *packageData, aliases map[string]map[string]bool) {
	valueType := typeOfExpr(arg, env, pkg)
	known := valueType.Name != "" || valueType.Kind != ""
	aliasable := !known || aliasableValue(valueType, pkg)
	if name, ok := rootLocalAlias(arg); ok && len(aliases[name]) > 0 && aliasable {
		for field := range aliases[name] {
			info.Writes[field] = true
		}
	}
	if !aliasable {
		return
	}
	ast.Inspect(arg, func(node ast.Node) bool {
		switch value := node.(type) {
		case *ast.FuncLit, *ast.CallExpr:
			return false
		case *ast.SelectorExpr:
			if !isExporterType(typeOfExpr(value.X, env, pkg), pkg) {
				return true
			}
			if fieldType, exists := pkg.fields[value.Sel.Name]; exists && aliasableValue(fieldType, pkg) {
				info.Writes[value.Sel.Name] = true
			}
		}
		return true
	})
}
