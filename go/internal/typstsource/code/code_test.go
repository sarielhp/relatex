package code

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// codeTestHost renders nothing: the test's listing is all text.
type codeTestHost struct{ core.Renderer }

func (codeTestHost) InlineRun(_ *core.Ctx, span *paperdoc.Span, _ string, _ core.Env) string {
	if span.Label != nil {
		return "@" + *span.Label
	}
	return ""
}

func (codeTestHost) MathRun(_ *core.Ctx, _ *paperdoc.Span, _ core.Env) string {
	return "$q_0$"
}

func (codeTestHost) LinkedFormula(_ *core.Ctx, _ *paperdoc.Span, body string, _ core.Env) string {
	return body
}

func (codeTestHost) RenderNodes(ctx *core.Ctx, ids []string, _ core.Env) string {
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, "NODE:"+ctx.Node(id).Type)
	}
	return strings.Join(parts, "\n\n")
}

// A listing is a raw block of its lines' printed text (decision 120).
func TestCodeIsARawBlock(t *testing.T) {
	line := func(id, value string) *paperdoc.Node {
		return &paperdoc.Node{ID: id, Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{{Type: "text", Text: &value}}}
	}
	ctx := core.New(core.DocFacts{Nodes: map[string]*paperdoc.Node{
		"c":  {ID: "c", Type: "code", Children: []string{"l1", "l2"}},
		"l1": line("l1", "struct customer {"),
		"l2": line("l2", "};"),
	}}, codeTestHost{})
	if got, want := Code(ctx, core.Env{}, ctx.Node("c")), `#raw(block: true, "struct customer {\n};")`; got != want {
		t.Errorf("code = %q, want %q", got, want)
	}
}

func TestCodeLineTerminatesReferences(t *testing.T) {
	ctx := core.New(core.DocFacts{Nodes: map[string]*paperdoc.Node{
		"l": {ID: "l", Type: "paragraph", Content: []*paperdoc.Span{
			{Type: "text", Text: new("see ")},
			{Type: "reference", Label: new("sec:a"), Text: new("1")},
		}},
	}}, codeTestHost{})
	got := codeLine(ctx, core.Env{}, ctx.Node("l"))
	if strings.ContainsAny(got, "\x01\x02") {
		t.Errorf("codeLine leaked raw RefMark bytes: %q", got)
	}
}

// A listing line keeps each span's recorded ink and inline style around its raw text.
func TestCodeLinePreservesColorAndInlineStyles(t *testing.T) {
	ctx := core.New(core.DocFacts{Nodes: map[string]*paperdoc.Node{
		"l": {ID: "l", Type: "paragraph", Content: []*paperdoc.Span{
			{Type: "text", Text: new("plain")},
			{Type: "text", Text: new("red"), Color: new("#ff0000")},
			{Type: "text", Text: new("styled"), Style: &paperdoc.Style{
				Shape:  new("it"),
				Series: new("b"),
			}, Decoration: new("underline"), Script: new("sub"), Lang: new("go"), Color: new("#00aa00")},
		}},
	}}, codeTestHost{})
	got := codeLine(ctx, core.Env{}, ctx.Node("l"))
	want := `#raw("plain")` +
		`#text(fill: rgb("#ff0000"))[#raw("red")]` +
		`#text(fill: rgb("#00aa00"))[#text(lang: "go")[#sub(typographic: false)[#underline[#strong[#emph[#raw("styled")]]]]]]`
	if got != want {
		t.Errorf("codeLine = %q, want %q", got, want)
	}
	if strings.Contains(got, `#text(lang: "go")[#raw("plain")]`) {
		t.Errorf("unstyled span was wrapped: %q", got)
	}
}

// An explicit line-break span is a forced Typst break, not an escaped raw call.
func TestCodeLinePreservesExplicitLineBreak(t *testing.T) {
	ctx := core.New(core.DocFacts{Nodes: map[string]*paperdoc.Node{
		"l": {ID: "l", Type: "paragraph", Content: []*paperdoc.Span{
			{Type: "text", Text: new("A")},
			{Type: "text", LineBreak: true},
			{Type: "text", Text: new("B")},
		}},
	}}, codeTestHost{})
	got := codeLine(ctx, core.Env{}, ctx.Node("l"))
	want := "#raw(\"A\") \\\n#raw(\"B\")"
	if got != want {
		t.Errorf("codeLine = %q, want %q", got, want)
	}
	if strings.Contains(got, `\#raw`) {
		t.Errorf("line break escaped the next raw span: %q", got)
	}
	if strings.ContainsAny(got, "\x01\x02") {
		t.Errorf("codeLine leaked raw sentinel bytes: %q", got)
	}
	if joined := joinCodeLines([]string{"#raw(\"A\") \\\n", `#raw("C")`}); joined != "#raw(\"A\") \\\n#raw(\"C\")" {
		t.Errorf("joinCodeLines doubled the break: %q", joined)
	} else if spaced := joinCodeLines([]string{`#raw("A")`, `#raw("C")`}); spaced != "#raw(\"A\") \\\n#raw(\"C\")" {
		t.Errorf("joinCodeLines lost the break: %q", spaced)
	}
}

func TestCodeMarksNonPlainAndPreservesDefaultStylePlain(t *testing.T) {
	ctx := core.New(core.DocFacts{Nodes: map[string]*paperdoc.Node{
		"plain":  {ID: "plain", Type: "code", Children: []string{"pl1"}},
		"pl1":    {ID: "pl1", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: new("x"), Style: &paperdoc.Style{Shape: new("n"), Series: new("m")}}}},
		"math":   {ID: "math", Type: "code", Children: []string{"ml1"}},
		"ml1":    {ID: "ml1", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: new("v=")}, {Type: "math", Node: new("m0")}}},
		"bold":   {ID: "bold", Type: "code", Children: []string{"bl1"}},
		"bl1":    {ID: "bl1", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: new("int"), Style: &paperdoc.Style{Series: new("b")}}}},
		"color":  {ID: "color", Type: "code", Children: []string{"cl1"}},
		"cl1":    {ID: "cl1", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: new("k"), Color: new("#ff0000")}}},
		"brk":    {ID: "brk", Type: "code", Children: []string{"rl1"}},
		"rl1":    {ID: "rl1", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: new("a"), LineBreak: true}, {Type: "text", Text: new("b")}}},
		"empty":  {ID: "empty", Type: "code", Children: []string{"el1"}},
		"el1":    {ID: "el1", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", LineBreak: true}}},
		"lang":   {ID: "lang", Type: "code", Children: []string{"ll1"}},
		"ll1":    {ID: "ll1", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: new("fn"), Lang: new("go")}}},
		"script": {ID: "script", Type: "code", Children: []string{"sl1"}},
		"sl1":    {ID: "sl1", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: new("2"), Script: new("super")}}},
		"deco":   {ID: "deco", Type: "code", Children: []string{"dl1"}},
		"dl1":    {ID: "dl1", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: new("u"), Decoration: new("underline")}}},
	}}, codeTestHost{})

	if got := Code(ctx, core.Env{}, ctx.Node("plain")); got != `#raw(block: true, "x")` {
		t.Errorf("default style code = %q, want plain raw block", got)
	}
	for _, id := range []string{"math", "bold", "color", "brk", "lang", "script", "deco"} {
		got := Code(ctx, core.Env{}, ctx.Node(id))
		if !strings.HasPrefix(got, "#align(left)[#par(first-line-indent: 0pt)[") || !strings.HasSuffix(got, "] <ltd-code>]") {
			t.Errorf("%s code = %q, want #align(left)[#par(first-line-indent: 0pt)[...] <ltd-code>]", id, got)
		}
	}
	if got := Code(ctx, core.Env{}, ctx.Node("empty")); got != "" {
		t.Errorf("empty non-plain code = %q, want empty string", got)
	}
}

func TestCodeSeparatesInterleavedFloatsAndMarksFallback(t *testing.T) {
	ctx := core.New(core.DocFacts{Nodes: map[string]*paperdoc.Node{
		"c1":  {ID: "c1", Type: "code", Children: []string{"r0", "p1", "f1", "p2"}},
		"r0":  {ID: "r0", Type: "paragraph", Content: []*paperdoc.Span{{Type: "rule"}}},
		"p1":  {ID: "p1", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: new("int"), Style: &paperdoc.Style{Series: new("b")}}}},
		"f1":  {ID: "f1", Type: "figure_float"},
		"p2":  {ID: "p2", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: new("return 0;")}}},
		"c2":  {ID: "c2", Type: "code", Children: []string{"p1", "lst"}},
		"lst": {ID: "lst", Type: "unordered_list"},
	}}, codeTestHost{})

	got := Code(ctx, core.Env{}, ctx.Node("c1"))
	want := "#align(left)[#par(first-line-indent: 0pt)[#strong[#raw(\"int\")] \\\n#raw(\"return 0;\")] <ltd-code>]\n\nNODE:figure_float"
	if got != want {
		t.Errorf("interleaved float code = %q, want %q", got, want)
	}
	if fb := Code(ctx, core.Env{}, ctx.Node("c2")); fb != "#[NODE:paragraph\n\nNODE:unordered_list] <ltd-code>" {
		t.Errorf("non-float fallback code = %q", fb)
	}
}
