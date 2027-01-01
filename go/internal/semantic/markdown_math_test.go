package semantic

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestMarkdownPairedDelimiterVariantsShipTeX(t *testing.T) {
	doc := map[string]any{
		"math_macros": map[string]any{
			"absv": map[string]any{
				"parameters": int64(1),
				"body":       `\mathopen\lvert #1\mathclose\rvert`,
				"paired":     map[string]any{"before": "", "open": `\lvert`, "close": `\rvert`, "after": "", "inner": "#1"},
			},
			"nrm": map[string]any{
				"parameters": int64(1),
				"body":       `\mathopen\lVert #1\mathclose\rVert`,
				"paired":     map[string]any{"before": "", "open": `\lVert`, "close": `\rVert`, "after": "", "inner": "#1"},
			},
			"cases": map[string]any{
				"parameters": int64(1),
				"body":       `\mathopen\{#1`,
				"paired":     map[string]any{"before": "", "open": `\{`, "close": `.`, "after": "", "inner": "#1"},
			},
			"badwrap": map[string]any{
				"parameters": int64(1),
				"body":       `\absv*{#1}`,
			},
		},
	}
	node := func(tex string) *paperdoc.Node {
		return paperdoc.NodeFromMap(map[string]any{"type": "math", "tex": map[string]any{"status": "verified", "form": "inline", "text": tex}})
	}
	m := &markdown{}
	m.export = &export{root: testRoot, w: m, doc: paperdoc.FromMap(doc)}

	cases := []struct {
		name string
		tex  string
		want string
		ok   bool
	}{
		{"starred abs", `\absv*{\frac{a}{b}}`, `\left\lvert \frac{a}{b}\right\rvert`, true},
		{"sized abs", `\absv[\big]{y}`, `\bigl\lvert y\bigr\rvert`, true},
		{"nested sized norm inside starred abs", `\absv*{\nrm[\Big]{x}}`, `\left\lvert \Bigl\lVert x\Bigr\rVert\right\rvert`, true},
		{"unknown size still falls back", `\absv[\large]{y}`, "", false},
		{"sized null delimiter falls back", `\cases[\big]{x}`, "", false},
		{"macro body with paired variant falls back", `\badwrap{x}`, "", false},
	}
	for _, tc := range cases {
		got, ok := m.authorMath(node(tc.tex))
		if ok != tc.ok || got != tc.want {
			t.Errorf("%s: got (%q, %v), want (%q, %v)", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

func TestMarkdownAuthorMathRefusesDollar(t *testing.T) {
	m := &markdown{}
	m.export = &export{root: testRoot, w: m, doc: paperdoc.FromMap(map[string]any{})}
	cases := []struct {
		name string
		tex  map[string]any
	}{
		{"inline", map[string]any{"status": "verified", "form": "inline", "text": `\text{$x$ is positive}`}},
		{"environment", map[string]any{"status": "verified", "form": "environment", "environment": "equation", "text": `\text{$x$}`}},
	}
	for _, tc := range cases {
		node := paperdoc.NodeFromMap(map[string]any{"type": "math", "tex": tc.tex})
		if got, ok := m.authorMath(node); ok || got != "" {
			t.Errorf("%s: authorMath = (%q, %v), want fallback", tc.name, got, ok)
		}
	}

	r1 := map[string]any{
		"id": "r1", "type": "math", "children": []any{},
		"tex": map[string]any{"status": "verified", "group": "g1", "row": int64(1), "rows": int64(2), "environment": "align*", "text": `\text{$x$}`},
	}
	r2 := map[string]any{
		"id": "r2", "type": "math", "children": []any{},
		"tex": map[string]any{"status": "verified", "group": "g1", "row": int64(2), "rows": int64(2), "environment": "align*", "text": `y`},
	}
	doc := paperdoc.FromMap(map[string]any{"nodes": map[string]any{"r1": r1, "r2": r2}})
	gm := &markdown{}
	gm.export = &export{root: testRoot, w: gm, doc: doc}
	if got, ok := gm.authorMath(doc.Nodes["r1"]); ok || got != "" {
		t.Errorf("group with dollar: authorMath = (%q, %v), want fallback", got, ok)
	}
}

func TestMarkdownAuthorMathEqnarrayColumns(t *testing.T) {
	m := &markdown{}
	m.export = &export{root: testRoot, w: m, doc: paperdoc.FromMap(map[string]any{})}
	node := paperdoc.NodeFromMap(map[string]any{"type": "math", "tex": map[string]any{
		"status": "verified", "form": "environment", "environment": "eqnarray*", "text": "a &=& b",
	}})
	got, ok := m.authorMath(node)
	want := "\\begin{aligned}\na &= b\n\\end{aligned}"
	if !ok || got != want {
		t.Errorf("authorMath eqnarray = (%q, %v), want (%q, true)", got, ok, want)
	}
	bad := paperdoc.NodeFromMap(map[string]any{"type": "math", "tex": map[string]any{
		"status": "verified", "form": "environment", "environment": "eqnarray*", "text": "\\lefteqn{x} &=& y",
	}})
	if got, ok := m.authorMath(bad); ok || got != "" {
		t.Errorf("authorMath lefteqn = (%q, %v), want fallback", got, ok)
	}
}

func TestMarkdownGroupMathExpandsPairedVariants(t *testing.T) {
	doc := map[string]any{
		"math_macros": map[string]any{
			"absv": map[string]any{
				"parameters": int64(1),
				"body":       `\mathopen\lvert #1\mathclose\rvert`,
				"paired":     map[string]any{"before": "", "open": `\lvert`, "close": `\rvert`, "after": "", "inner": "#1"},
			},
		},
	}
	r1 := map[string]any{
		"type": "math",
		"tex":  map[string]any{"status": "verified", "group": "g1", "row": int64(1), "rows": int64(2), "environment": "align*", "text": `a &= \absv*{x}`},
	}
	r2 := map[string]any{
		"type": "math",
		"tex":  map[string]any{"status": "verified", "group": "g1", "row": int64(2), "rows": int64(2), "environment": "align*", "text": `b &= \absv[\big]{y}`},
	}
	doc["nodes"] = map[string]any{"r1": r1, "r2": r2}
	typedDoc := paperdoc.FromMap(doc)
	m := &markdown{}
	m.export = &export{root: testRoot, w: m, doc: typedDoc}
	got, ok := m.authorMath(typedDoc.Nodes["r1"])
	want := "\\begin{aligned}\na &= \\left\\lvert x\\right\\rvert\\\\\nb &= \\bigl\\lvert y\\bigr\\rvert\n\\end{aligned}"
	if !ok || got != want {
		t.Fatalf("groupMath: got (%q, %v), want (%q, true)", got, ok, want)
	}
}
