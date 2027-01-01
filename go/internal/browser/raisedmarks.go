package browser

import (
	"maps"
	"slices"
)

// The page shows a raised mark ("Li$^{1,2}$") as a small text that stands higher, and not as a script, after the text before the formula
// (html/raisedmarks.go), which the formula's node does not hold. withoutMarkNames makes the script on nothing of it again, from exactly the
// form the page writes, before the formulas are compared.
func withoutMarkNames(formulas []any) []any {
	result := slices.Clone(formulas)
	for i, value := range formulas {
		formula := asMap(value)
		tree := asMap(formula["tree"])
		if bare, found := unnamedMark(tree); found {
			formula = maps.Clone(formula)
			formula["tree"] = bare
			result[i] = formula
		}
	}
	return result
}

// unnamedMark goes down to the script a formula consists of: the first child of <math>, of its <semantics> and of its row.
func unnamedMark(tree map[string]any) (map[string]any, bool) {
	children, _ := tree["children"].([]any)
	if len(children) == 0 {
		return tree, false
	}
	switch tree["tag"] {
	case "math", "semantics", "mrow":
		child, found := unnamedMark(asMap(children[0]))
		if !found {
			return tree, false
		}
		return withChildren(tree, append([]any{child}, children[1:]...)), true
	case "mpadded":
		style := asMap(children[0])
		raised, _ := style["children"].([]any)
		if len(children) != 1 || len(raised) != 1 || style["tag"] != "mstyle" ||
			!maps.Equal(asMap(tree["attributes"]), map[string]any{"style": "padding-top:0.363em;padding-inline-end:0.056em", "voffset": "0.363em"}) ||
			!maps.Equal(asMap(style["attributes"]), map[string]any{"displaystyle": "false", "scriptlevel": "1"}) {
			return tree, false
		}
		nothing := map[string]any{"tag": "mrow", "attributes": map[string]any{}, "children": []any{}}
		script := map[string]any{"tag": "msup", "attributes": map[string]any{}}
		return withChildren(script, []any{nothing, withoutAsterisks(asMap(raised[0]))}), true
	}
	return tree, false
}

func withoutAsterisks(tree map[string]any) map[string]any {
	children, _ := tree["children"].([]any)
	if tree["tag"] == "mo" && len(children) == 1 && children[0] == "∗" {
		return unnamed(tree, "intent", "asterisk")
	}
	bare := slices.Clone(children)
	for i, child := range children {
		if inner, ok := child.(map[string]any); ok {
			bare[i] = withoutAsterisks(inner)
		}
	}
	return withChildren(tree, bare)
}

func withChildren(tree map[string]any, children []any) map[string]any {
	tree = maps.Clone(tree)
	tree["children"] = children
	return tree
}

// unnamed is a tree without the attribute, where it has this value.
func unnamed(tree map[string]any, name, value string) map[string]any {
	attributes := asMap(tree["attributes"])
	if attributes[name] != value {
		return tree
	}
	attributes = maps.Clone(attributes)
	delete(attributes, name)
	tree = maps.Clone(tree)
	tree["attributes"] = attributes
	return tree
}
