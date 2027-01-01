package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/theorems"
	"github.com/sarielhp/relatex/internal/typstsource/typstmath"
)

// A proof whose head is its own span with no full stop (papers/0089: a bold "Proof" span
// before the body) prints the template's head once, not the span's beside it.
func TestProofHeadSpanIsNotPrintedTwice(t *testing.T) {
	textNode := func(id string, spans ...*paperdoc.Span) *paperdoc.Node {
		return &paperdoc.Node{ID: id, Type: "paragraph", Children: []string{}, Content: spans}
	}
	span := func(value string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: new(value)} }
	nodes := map[string]*paperdoc.Node{
		"root":  {ID: "root", Type: "document", Children: []string{"p"}},
		"p":     {ID: "p", Type: "proof", Children: []string{"t"}},
		"t":     textNode("t", span("Proof"), span(" Take an epsilon and"), span(" find a K."), span(" □")),
		"other": textNode("other", span("Body words are not a head.")),
	}
	e := hosted(core.DocFacts{Document: &paperdoc.Document{Root: "root", Nodes: nodes}, Nodes: nodes},
		seeded(&testWriter{}, core.LabelState{ByTarget: map[string][]string{}, Placed: map[string]string{}}))
	if got, want := renderNodeOnly(e.ctx, core.Env{}, "p"), "#proof[Take an epsilon and find a K.]"; got != want {
		t.Errorf("proof = %q, want %q", got, want)
	}
	// A body paragraph opening with the word Proof in one span with its text keeps its text.
	if skip, _, ok := theorems.ProofHeadSpan(nodes["other"]); ok {
		t.Errorf("proofHeadSpan(body) = %d, true; want no head span", skip)
	}
}

// The printed end mark stands inside the wrapper its span renders in (#text[… □],
// papers6/0785): dropping it keeps the wrapper balanced, the template's mark is the one.
func TestProofEndMarkInsideAWrapperIsDropped(t *testing.T) {
	for body, want := range map[string]string{
		`#text(lang: "en")[See it. □]`: `#text(lang: "en")[See it.]`,
		"#strong[QED]":                 "#strong[]",
		"See it. □":                    "See it.",
		"The square □ is drawn. □ □":   "The square □ is drawn. □",
		"The square □ is drawn. □":     "The square □ is drawn.",
		"#text(lang: \"en\")[□]":       "#text(lang: \"en\")[]",
	} {
		if got, _ := theorems.TakeEndMark(body); got != want {
			t.Errorf("takeEndMark(%q) = %q, want %q", body, got, want)
		}
	}
	for body, want := range map[string]string{
		"See it. $□$]) ]": "$□$", "See it. $□$": "$□$", "See it. ■": "■", "See it.": "", "Let $A = □$": "", "(see □)": "",
	} {
		if _, got := theorems.TakeEndMark(body); got != want {
			t.Errorf("mark of %q = %q, want %q", body, got, want)
		}
	}
}

// An unordered item carrying its own "(i)" label prints that label instead of a bullet
// (papers/0089): the run is an enum in that numbering, the labels off its bodies.
func TestExplicitListLabelsPrintInsteadOfABullet(t *testing.T) {
	item := func(id string) *paperdoc.Node {
		return &paperdoc.Node{ID: id, Type: "list_item", Children: []string{id + "p"}}
	}
	paragraph := func(id, value string) *paperdoc.Node {
		return &paperdoc.Node{ID: id, Type: "paragraph", Children: []string{},
			Content: []*paperdoc.Span{{Type: "text", Text: new(value)}}}
	}
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"l"}},
		"l":    {ID: "l", Type: "unordered_list", Children: []string{"i1", "i2"}},
		"i1":   item("i1"), "i2": item("i2"),
		"i1p": paragraph("i1p", "(i) The first case holds."),
		"i2p": paragraph("i2p", "(ii) The second case follows."),
	}
	got := renderNodeOnly(headTestExporter(nodes).ctx, core.Env{}, "l")
	want := `#enum(numbering: "(i)", start: 1, [The first case holds.], [The second case follows.])`
	if got != want {
		t.Errorf("list = %q, want %q", got, want)
	}
}

// An unordered item printing the list's marker as a formula span ($•$ …, papers5/1289)
// prints that marker once, as a formula: the span is the marker, not text beside the
// list's bullet, and a following item opening with a letter word keeps its text.
func TestMathBulletSpanIsTheListsBullet(t *testing.T) {
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"l"}},
		"l":    {ID: "l", Type: "unordered_list", Children: []string{"i1", "i2"}},
		"i1":   {ID: "i1", Type: "list_item", Children: []string{"p1"}},
		"i2":   {ID: "i2", Type: "list_item", Children: []string{"p2"}},
		"p1": {ID: "p1", Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{
			{Type: "math", Node: new("m")},
			{Type: "text", Text: new(" Oracle. All labels are available.")},
		}},
		"p2": {ID: "p2", Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{
			{Type: "text", Text: new("A test of the oracle follows.")},
		}},
		"m": {ID: "m", Type: "math", MathML: new(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>•</mi></math>`)},
	}
	e := headTestExporter(nodes)
	e.ctx.Math = &typstmath.MathWriter{}
	got := renderNodeOnly(e.ctx, core.Env{}, "l")
	want := "#list(marker: none, [$bullet$ Oracle. All labels are available.], [• A test of the oracle follows.])"
	if got != want {
		t.Errorf("mixed list = %q, want %q", got, want)
	}

	nodes["p2"].Content = []*paperdoc.Span{
		{Type: "math", Node: new("m")},
		{Type: "text", Text: new(" A test of the oracle follows.")},
	}
	got = renderNodeOnly(headTestExporter(nodes).ctx, core.Env{}, "l")
	want = "#list(marker: $bullet$, [Oracle. All labels are available.], [A test of the oracle follows.])"
	if got != want {
		t.Errorf("uniform math-bullet list = %q, want %q", got, want)
	}
}

// A listing is its lines raw: code characters print exactly as the model records them
// (U+2212 for a hyphen, curly quotes, papers2/0426's YAML), and indentation a line
// records stands.
func TestCodeLinesKeepTheirCharactersAndIndentation(t *testing.T) {
	line := func(id, value string) *paperdoc.Node {
		return &paperdoc.Node{ID: id, Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{{Type: "text", Text: new(value)}}}
	}
	nodes := map[string]*paperdoc.Node{
		"c":  {ID: "c", Type: "code", Children: []string{"l1", "l2", "l3", "l4"}},
		"l1": line("l1", "− role: system"),
		"l2": line("l2", "  content: |−"),
		"l3": line("l3", ""),
		"l4": line("l4", "    1. ‘text‘ (str)"),
	}
	e := hosted(core.DocFacts{Nodes: nodes}, seeded(&testWriter{}, core.LabelState{ByTarget: map[string][]string{}, Placed: map[string]string{}}))
	got := renderNodeOnly(e.ctx, core.Env{}, "c")
	want := "#raw(block: true, \"− role: system\\n  content: |−\\n\\n    1. ‘text‘ (str)\")"
	if got != want {
		t.Errorf("code = %q, want %q", got, want)
	}
}

// A display inside a theorem is an explicit block equation (papers/0089): the theorem's
// styling cannot set it inline in the text flow.
func TestDisplayInATheoremStaysADisplay(t *testing.T) {
	semantics := &paperdoc.Semantics{Title: new("Theorem"), Environment: new("theorem"), Counter: new("theorem"), PrintedHead: new("Theorem 1.")}
	textNode := func(id, value string) *paperdoc.Node {
		return &paperdoc.Node{ID: id, Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{{Type: "text", Text: new(value)}}}
	}
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"t"}},
		"t":    {ID: "t", Type: "theorem", Children: []string{"p", "d"}, Semantics: semantics},
		"p":    textNode("p", "Theorem 1. For every k we have"),
		"d":    {ID: "d", Type: "display_math", Content: []*paperdoc.Span{{Type: "math", Node: new("m")}}},
		"m":    {ID: "m", Type: "math", MathML: new(blockX)},
	}
	e := headTestExporter(nodes)
	e.ctx.Math = &typstmath.MathWriter{}
	got := renderNodeOnly(e.ctx, core.Env{}, "t")
	if !strings.Contains(got, "#math.equation(block: true, numbering: none, $x$)") {
		t.Errorf("theorem display not an explicit block equation:\n%s", got)
	}
	if strings.Contains(got, "$ x $ <ltd-nonumber>") {
		t.Errorf("theorem display in the bare form:\n%s", got)
	}
}

// A table float whose caption the model orders before its body (papers/0060) captions
// above the table; a figure whose caption follows its body keeps the default below.
func TestCaptionBeforeTheBodyStaysOnTop(t *testing.T) {
	build := func(order []any) string {
		float := map[string]any{"id": "f", "type": "table_float", "children": order}
		caption := map[string]any{"id": "cap", "type": "float_caption", "children": []any{"capp"},
			"semantics": map[string]any{"printed_head": "Table 1", "kind": "caption"}}
		capp := map[string]any{"id": "capp", "type": "paragraph", "content": []any{boldText("Table 1:"), text(" Libraries used.")}}
		body := map[string]any{"id": "body", "type": "paragraph", "content": []any{text("cell")}}
		out, _ := renderTest(t, testDocument([]map[string]any{float}, []map[string]any{caption, capp, body}, nil))
		return out
	}
	if above := build([]any{"cap", "body"}); !strings.Contains(above, "caption: figure.caption(position: top)[Libraries used.]") {
		t.Errorf("caption before the table is not on top:\n%s", above)
	}
	if below := build([]any{"body", "cap"}); strings.Contains(below, "position: top") {
		t.Errorf("caption after the body moved on top:\n%s", below)
	}
}

// An ordered list's numbering kind comes from the run of its labels (papers/0198:
// (i), (ii), (iii) is roman — not the alphabet from (i) alone, which would print
// (i), (j), (k); (i), (j), (k) stays the alphabet).
func TestOrderedListKindComesFromTheRun(t *testing.T) {
	build := func(labels []string) string {
		nodes := map[string]*paperdoc.Node{
			"root": {ID: "root", Type: "document", Children: []string{"l"}},
			"l":    {ID: "l", Type: "ordered_list", Children: []string{}},
		}
		for index, label := range labels {
			item, para := "i"+string(rune('1'+index)), "p"+string(rune('1'+index))
			nodes["l"].Children = append(nodes["l"].Children, item)
			nodes[item] = &paperdoc.Node{ID: item, Type: "list_item", Children: []string{para}}
			nodes[para] = &paperdoc.Node{ID: para, Type: "paragraph", Children: []string{},
				Content: []*paperdoc.Span{{Type: "text", Text: new(label + " Case holds here.")}}}
		}
		return renderNodeOnly(headTestExporter(nodes).ctx, core.Env{}, "l")
	}
	if got, want := build([]string{"(i)", "(ii)", "(iii)"}),
		`#enum(numbering: "(i)", start: 1, [Case holds here.], [Case holds here.], [Case holds here.])`; got != want {
		t.Errorf("roman list = %q, want %q", got, want)
	}
	if got := build([]string{"(i)", "(j)", "(k)"}); !strings.Contains(got, `#enum(numbering: "(a)", start: 9,`) {
		t.Errorf("alphabetic list = %q, want (a) numbering from 9", got)
	}
}

// A proof whose body opens with a list prints its head once (papers/0185): the head
// the first item opens with is the template's, and the item's own label is the list's.
func TestProofOpeningWithAListPrintsItsHeadOnce(t *testing.T) {
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"pr"}},
		"pr":   {ID: "pr", Type: "proof", Children: []string{"l"}},
		"l":    {ID: "l", Type: "unordered_list", Children: []string{"i1", "i2"}},
		"i1":   {ID: "i1", Type: "list_item", Children: []string{"p1"}},
		"i2":   {ID: "i2", Type: "list_item", Children: []string{"p2"}},
		"p1":   {ID: "p1", Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{{Type: "text", Text: new(" Proof. (a) This follows.")}}},
		"p2":   {ID: "p2", Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{{Type: "text", Text: new("(b) Use the bound.")}}},
	}
	got := renderNodeOnly(headTestExporter(nodes).ctx, core.Env{}, "pr")
	want := `#proof[#enum(numbering: "(a)", start: 1, [This follows.], [Use the bound.])]`
	if got != want {
		t.Errorf("proof = %q, want %q", got, want)
	}
}

// An optional proof head replaces "Proof" (papers4/1081: \begin{proof}[Safety]
// prints "Safety."): an italic head span of its own is the template's title.
func TestOptionalProofHeadReplacesProof(t *testing.T) {
	italic := &paperdoc.Style{Shape: new("it")}
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"pr"}},
		"pr":   {ID: "pr", Type: "proof", Children: []string{"t"}},
		"t": {ID: "t", Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{
			{Type: "text", Text: new(" Safety."), Style: italic},
			{Type: "text", Text: new(" We proved it safe.")},
		}},
	}
	e := headTestExporter(nodes)
	if got, want := renderNodeOnly(e.ctx, core.Env{}, "pr"), "#proof(title: [Safety])[We proved it safe.]"; got != want {
		t.Errorf("proof = %q, want %q", got, want)
	}
}

// A \qedhere of a paper whose mark is a formula ($\Box$) prints the formula at the display's line (papers4/1041).
func TestQedhereFormulaMarkStaysAFormula(t *testing.T) {
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"pr"}},
		"pr":   {ID: "pr", Type: "proof", Children: []string{"t", "d", "q"}},
		"t":    {ID: "t", Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{{Type: "text", Text: new("Proof. We have a bound.")}}},
		"d":    {ID: "d", Type: "display_math", Content: []*paperdoc.Span{{Type: "math", Node: new("m")}}},
		"m":    {ID: "m", Type: "math", MathML: new(blockX)},
		"box":  {ID: "box", Type: "math", MathML: new("<math xmlns=\"http://www.w3.org/1998/Math/MathML\"><mi>□</mi></math>")},
		"q":    {ID: "q", Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{{Type: "math", Node: new("box")}}},
	}
	e := headTestExporter(nodes)
	e.ctx.Math = &typstmath.MathWriter{}
	want := "#ltd-end-marked([#math.equation(block: true, numbering: none, $x$) <ltd-nonumber>], [$□$])"
	if got := renderNodeOnly(e.ctx, core.Env{}, "pr"); !strings.Contains(got, want) {
		t.Errorf("proof = %q, want it to contain %q", got, want)
	}
}

// A \qedhere mark after a display sits on the display's line at the right
// (papers4/1267): it is not left on its own line as an empty #align(right)[].
func TestQedhereMarkSitsOnTheDisplaysLine(t *testing.T) {
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"pr"}},
		"pr":   {ID: "pr", Type: "proof", Children: []string{"t", "d", "q"}},
		"t":    {ID: "t", Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{{Type: "text", Text: new("Proof. We have a bound.")}}},
		"d":    {ID: "d", Type: "display_math", Content: []*paperdoc.Span{{Type: "math", Node: new("m")}}},
		"m":    {ID: "m", Type: "math", MathML: new(blockX)},
		"q": {ID: "q", Type: "paragraph", Align: new("right"), Children: []string{}, Content: []*paperdoc.Span{
			{Type: "symbol", Name: new("qed_open_square")},
		}},
	}
	e := headTestExporter(nodes)
	e.ctx.Math = &typstmath.MathWriter{}
	got := renderNodeOnly(e.ctx, core.Env{}, "pr")
	for _, want := range []string{
		"#proof(qed: false)[We have a bound.",
		"#ltd-end-marked([#math.equation(block: true, numbering: none, $x$) <ltd-nonumber>], [#sym.square.stroked])",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("proof = %q, want it to contain %q", got, want)
		}
	}
	if strings.Contains(got, "#align(right)[]") || strings.Contains(got, "#align(right)[□]") {
		t.Errorf("proof leaves the mark on its own line: %q", got)
	}
}

// Mixed itemize (some items labelled, some plain): the plain items keep their bullet
// and the labelled items print their label.
func TestMixedItemizePlainItemsKeepTheirBullet(t *testing.T) {
	para := func(id, value string) *paperdoc.Node {
		return &paperdoc.Node{ID: id, Type: "paragraph", Children: []string{},
			Content: []*paperdoc.Span{{Type: "text", Text: new(value)}}}
	}
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"l"}},
		"l":    {ID: "l", Type: "unordered_list", Children: []string{"i1", "i2", "i3"}},
		"i1":   {ID: "i1", Type: "list_item", Children: []string{"p1"}},
		"i2":   {ID: "i2", Type: "list_item", Children: []string{"p2"}},
		"i3":   {ID: "i3", Type: "list_item", Children: []string{"p3"}},
		"p1":   para("p1", "(i) Labelled one."),
		"p2":   para("p2", "Plain two follows."),
		"p3":   para("p3", "(iii) Labelled three."),
	}
	got := renderNodeOnly(headTestExporter(nodes).ctx, core.Env{}, "l")
	want := "#list(marker: none, [(i) Labelled one.], [• Plain two follows.], [(iii) Labelled three.])"
	if got != want {
		t.Errorf("list = %q, want %q", got, want)
	}
}

// An item whose label is a formula ($(i=1)$ …, papers/0185) keeps no bullet: the math
// label is its label, a plain item beside it keeps its bullet.
func TestMathLabelledItemsPrintNoBullet(t *testing.T) {
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"l"}},
		"l":    {ID: "l", Type: "unordered_list", Children: []string{"i1", "i2", "i3"}},
		"i1":   {ID: "i1", Type: "list_item", Children: []string{"p1"}},
		"i2":   {ID: "i2", Type: "list_item", Children: []string{"p2"}},
		"i3":   {ID: "i3", Type: "list_item", Children: []string{"p3"}},
		"p1": {ID: "p1", Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{
			{Type: "math", Node: new("m1")},
			{Type: "text", Text: new(" We know that.")},
		}},
		"p2": {ID: "p2", Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{
			{Type: "text", Text: new("(")},
			{Type: "math", Node: new("m2")},
			{Type: "text", Text: new(") We know that.")},
		}},
		"p3": {ID: "p3", Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{
			{Type: "text", Text: new("Plain words follow.")},
		}},
		"m1": {ID: "m1", Type: "math", MathML: new(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>(i=1)</mi></math>`)},
		"m2": {ID: "m2", Type: "math", MathML: new(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>i=2</mi></math>`)},
	}
	e := headTestExporter(nodes)
	e.ctx.Math = &typstmath.MathWriter{}
	got := renderNodeOnly(e.ctx, core.Env{}, "l")
	if !strings.Contains(got, "#list(marker: none, [$") {
		t.Errorf("list = %q, want a marker-less list opening with the math label", got)
	}
	if strings.Contains(got, "• $") || strings.Contains(got, "[• ($") {
		t.Errorf("list = %q, want no bullet on a math-labelled item", got)
	}
	if !strings.Contains(got, "[• Plain words follow.]") {
		t.Errorf("list = %q, want the plain item to keep its bullet", got)
	}
}

// A description item prints its bold label and no bullet (papers/0027).
func TestDescriptionItemsPrintNoBullet(t *testing.T) {
	bold := &paperdoc.Style{Series: new("b")}
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"l"}},
		"l":    {ID: "l", Type: "description_list", Children: []string{"i1", "i2"}},
		"i1":   {ID: "i1", Type: "list_item", Children: []string{"p1"}},
		"i2":   {ID: "i2", Type: "list_item", Children: []string{"p2"}},
		"p1": {ID: "p1", Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{
			{Type: "text", Text: new("(a)"), Style: bold},
			{Type: "text", Text: new(" the graph is threshold;")},
		}},
		"p2": {ID: "p2", Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{
			{Type: "text", Text: new("(b)"), Style: bold},
			{Type: "text", Text: new(" it is a split graph.")},
		}},
	}
	got := renderNodeOnly(headTestExporter(nodes).ctx, core.Env{}, "l")
	if !strings.HasPrefix(got, "#list(marker: none, ") {
		t.Errorf("list = %q, want a marker-less list", got)
	}
	if !strings.Contains(got, "#strong[(a)] the graph is threshold;") || strings.Contains(got, "•") {
		t.Errorf("list = %q, want the bold label and no bullet", got)
	}
}

// A code line holding a formula prints its text exactly as recorded (papers/0004:
// a straight ' and a '*' stay, a U+2212 stays), never through markup's smart quotes.
func TestCodeLineWithMathKeepsItsCharacters(t *testing.T) {
	nodes := map[string]*paperdoc.Node{
		"c": {ID: "c", Type: "code", Children: []string{"l1", "l2"}},
		"l1": {ID: "l1", Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{
			{Type: "text", Text: new("ECAI'24 *star* − done")},
		}},
		"l2": {ID: "l2", Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{
			{Type: "text", Text: new("value − ")},
			{Type: "math", Node: new("m")},
			{Type: "text", Text: new(" qubit")},
		}},
		"m": {ID: "m", Type: "math", MathML: new(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi></math>`)},
	}
	e := hosted(core.DocFacts{Nodes: nodes}, seeded(&testWriter{}, core.LabelState{ByTarget: map[string][]string{}, Placed: map[string]string{}}))
	got := renderNodeOnly(e.ctx, core.Env{}, "c")
	for _, want := range []string{`#raw("ECAI'24 *star* − done")`, `#raw("value − ")`, `$x$`, `#raw(" qubit")`} {
		if !strings.Contains(got, want) {
			t.Errorf("code = %q, want it to contain %q", got, want)
		}
	}
	if strings.Contains(got, "’24") || strings.Contains(got, "∗") {
		t.Errorf("code = %q, want no smart-quoted or folded characters", got)
	}
}

// A proof whose body opens with its own italic "Proof:" span replaces the template's head
// (papers6/1367): "Proof. Proof:" never prints.
func TestProofBodyHeadWithColonReplacesTemplateHead(t *testing.T) {
	italic := &paperdoc.Style{Shape: new("it")}
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"pr"}},
		"pr":   {ID: "pr", Type: "proof", Children: []string{"t"}},
		"t": {ID: "t", Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{
			{Type: "text", Text: new("Proof:"), Style: italic},
			{Type: "text", Text: new(" The problem splits.")},
		}},
	}
	got := renderNodeOnly(headTestExporter(nodes).ctx, core.Env{}, "pr")
	if !strings.HasPrefix(got, "#proof(head: false)[") || strings.Count(got, "Proof") != 1 {
		t.Errorf("proof = %q, want one own head and head: false", got)
	}
}

// A proof head naming its target through a reference prints once (papers3/0580:
// "Proof of Theorem 1.12." with the reference span carrying the leading space, so the
// marked head reads "Proof of" + marker; papers3/0773: "Proof of Proposition 3.1:"
// with a colon, the body's own head). A plain numbered target's dots are not the
// head's stop.
func TestProofOfReferenceHeadPrintedOnce(t *testing.T) {
	reference := &paperdoc.Span{Type: "reference", Text: new(" Theorem 1.12")}
	build := func(spans ...*paperdoc.Span) (string, *paperdoc.Node) {
		head := &paperdoc.Node{ID: "t", Type: "paragraph", Children: []string{}, Content: spans}
		nodes := map[string]*paperdoc.Node{
			"root": {ID: "root", Type: "document", Children: []string{"pr"}},
			"pr":   {ID: "pr", Type: "proof", Children: []string{"t"}},
			"t":    head,
		}
		return renderNodeOnly(headTestExporter(nodes).ctx, core.Env{}, "pr"), head
	}
	text := func(value string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: new(value)} }

	got, lead := build(text(" Proof of"), reference, text("."), text(" Take a bound."))
	if skip, title, colon := theorems.ProofHeadOf(lead); colon || title != "Proof of\x00" || skip != 12 {
		t.Errorf("dot head = (%d, %q, %v), want the head through its full stop", skip, title, colon)
	}
	if !strings.HasPrefix(got, "#proof(title: [") || strings.Count(got, "Proof of") != 1 || !strings.Contains(got, "Take a bound.") {
		t.Errorf("dot proof = %q, want one reference head as title and the body after it", got)
	}

	got, _ = build(text("Proof of Proposition"), reference, text(":"), text(" We first prove it."))
	if !strings.HasPrefix(got, "#proof(head: false)[") || strings.Count(got, "Proof of") != 1 || !strings.Contains(got, "We first prove it.") {
		t.Errorf("colon proof = %q, want the body's own colon head printed once", got)
	}

	got, _ = build(text("Proof of Theorem 1.12. Take a bound."))
	if !strings.HasPrefix(got, "#proof(title: [") || strings.Count(got, "Proof of") != 1 || !strings.Contains(got, "[Take a bound.]") {
		t.Errorf("numbered proof = %q, want the whole numbered head as title", got)
	}

	// The stop needs no space after it ("Proof." then a reference span), and a number's dot
	// is never the stop ("Proof of Theorem 1.12 shows" has no head).
	formula := &paperdoc.Span{Type: "reference", Text: new("Lemma 2")}
	_, lead = build(text("Proof."), formula, text(" is small."))
	if skip, title, colon := theorems.ProofHeadOf(lead); skip != 6 || title != "Proof" || colon {
		t.Errorf("glued head = (%d, %q, %v), want the plain head through its stop", skip, title, colon)
	}
	_, lead = build(text("Proof of Theorem 1.12 shows it"))
	if skip, title, _ := theorems.ProofHeadOf(lead); skip != 0 || title != "" {
		t.Errorf("unstopped head = (%d, %q), want no head cut at the number's dot", skip, title)
	}
	_, lead = build(text("Proof: it is small."))
	if _, _, colon := theorems.ProofHeadOf(lead); colon {
		t.Errorf("a bare colon head is no reference head")
	}
}

// An unordered item labelled "(A1)" prints that label and no bullet (papers/0060).
func TestLetterNumberLabelsPrintNoBullet(t *testing.T) {
	nodes := map[string]*paperdoc.Node{"root": {ID: "root", Type: "document", Children: []string{"l"}},
		"l": {ID: "l", Type: "unordered_list", Children: []string{"i1", "i2"}}}
	for _, id := range []string{"i1", "i2"} {
		nodes[id] = &paperdoc.Node{ID: id, Type: "list_item", Children: []string{id + "p"}}
		nodes[id+"p"] = &paperdoc.Node{ID: id + "p", Type: "paragraph", Children: []string{},
			Content: []*paperdoc.Span{{Type: "text", Text: new("(A" + id[1:] + ") holds.")}}}
	}
	got := renderNodeOnly(headTestExporter(nodes).ctx, core.Env{}, "l")
	if strings.Contains(got, "•") || !strings.Contains(got, "(A1) holds.") || !strings.Contains(got, "(A2) holds.") {
		t.Errorf("list = %q, want labels without bullets", got)
	}
}

// A short multi-row display is one unbreakable block, so a page foot cannot
// take its first rows (papers/0036 after eq. (3)); a taller one may break
// between rows, and a one-row display is already whole. The paragraph
// leading into a display is sticky, so it stays with the display as TeX's
// \predisplaypenalty keeps it; a paragraph before no display is untouched.
func TestDisplayKeepsItsLeadInAndShortRowsTogether(t *testing.T) {
	aligned := func(rows int) string {
		var mathml strings.Builder
		mathml.WriteString(`<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="aligned">`)
		for range rows {
			mathml.WriteString(`<mtr><mtd><mi>x</mi></mtd><mtd><mo>=</mo></mtd><mtd><mi>y</mi></mtd></mtr>`)
		}
		mathml.WriteString(`</mtable></math>`)
		return mathml.String()
	}
	para := func(id, value string) *paperdoc.Node {
		return &paperdoc.Node{ID: id, Type: "paragraph", Children: []string{},
			Content: []*paperdoc.Span{{Type: "text", Text: new(value)}}}
	}
	disp := func(id, mathID string) *paperdoc.Node {
		return &paperdoc.Node{ID: id, Type: "display_math",
			Content: []*paperdoc.Span{{Type: "math", Node: new(mathID)}}}
	}
	nodes := map[string]*paperdoc.Node{
		"p1": para("p1", "The bound holds where"),
		"d1": disp("d1", "m1"),
		"m1": {ID: "m1", Type: "math", MathML: new(aligned(2))},
		"p2": para("p2", "A tall system follows"),
		"d2": disp("d2", "m2"),
		"m2": {ID: "m2", Type: "math", MathML: new(aligned(markup.MaxKeptRows + 1))},
		"p3": para("p3", "One line also follows"),
		"d3": disp("d3", "m3"),
		"m3": {ID: "m3", Type: "math", MathML: new(blockX)},
		"p4": para("p4", "Closing words stand alone."),
	}
	e := headTestExporter(nodes)
	e.ctx.Math = &typstmath.MathWriter{}
	sequence := []string{"p1", "d1", "p2", "d2", "p3", "d3", "p4"}
	nodes["sec"] = &paperdoc.Node{ID: "sec", Type: "section", Children: sequence}
	e.ctx.Parents = core.IndexTree([]string{"sec"}, func(string) []string { return sequence })
	got := renderNodeSlice(e.ctx, core.Env{}, sequence)
	if strings.Count(got, "#block(breakable: false, width: 100%, spacing: ltd-room)[") != 1 {
		t.Errorf("output = %q, want exactly the short display unbreakable", got)
	}
	if strings.Count(got, "#block(sticky: true)[") != 3 {
		t.Errorf("output = %q, want the three lead-in paragraphs sticky", got)
	}
	if strings.Contains(got, "#block(sticky: true)[Closing") {
		t.Errorf("output = %q, want no sticky wrap before no display", got)
	}
	// In a proof the body paragraphs after the head paragraph are sticky too;
	// the head paragraph itself runs in after "Proof." and is not wrapped.
	proofNodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"pr"}},
		"pr":   {ID: "pr", Type: "proof", Children: []string{"hp", "p2", "d"}},
		"hp":   para("hp", "Proof. We have a bound."),
		"p2":   para("p2", "Then the estimate follows"),
		"d":    disp("d", "m"),
		"m":    {ID: "m", Type: "math", MathML: new(blockX)},
	}
	pe := headTestExporter(proofNodes)
	pe.ctx.Math = &typstmath.MathWriter{}
	pe.ctx.Parents = core.IndexTree([]string{"pr", "root"}, func(id string) []string { return proofNodes[id].Children })
	got = renderNodeOnly(pe.ctx, core.Env{}, "pr")
	if !strings.Contains(got, "#block(sticky: true)[Then the estimate follows]") {
		t.Errorf("proof = %q, want its second paragraph sticky before the display", got)
	}
	if strings.Contains(got, "#block(sticky: true)[We have a bound.]") ||
		strings.Contains(got, "#block(sticky: true)[Proof. We have a bound.]") {
		t.Errorf("proof = %q, want its head paragraph unwrapped", got)
	}
}

// A proof carrying a display taller than maxKeptRows (papers6/1525: a 21-row
// display with a footnote after it) is set in two parts at the display: one
// breakable proof block holding the whole display trips Typst 0.15.1's PDF tag
// builder ("tags weren't properly closed") when a page breaks inside it. The
// first part keeps the head and drops the end mark; the second continues it.
func TestProofWithTallDisplaySplitsAtTheDisplay(t *testing.T) {
	aligned := func(rows int) string {
		var mathml strings.Builder
		mathml.WriteString(`<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="aligned">`)
		for range rows {
			mathml.WriteString(`<mtr><mtd><mi>x</mi></mtd><mtd><mo>=</mo></mtd><mtd><mi>y</mi></mtd></mtr>`)
		}
		mathml.WriteString(`</mtable></math>`)
		return mathml.String()
	}
	para := func(id, value string) *paperdoc.Node {
		return &paperdoc.Node{ID: id, Type: "paragraph", Children: []string{},
			Content: []*paperdoc.Span{{Type: "text", Text: new(value)}}}
	}
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"pr"}},
		"pr":   {ID: "pr", Type: "proof", Children: []string{"hp", "p2", "d", "p3"}},
		"hp":   para("hp", "Proof. We have a bound."),
		"p2":   para("p2", "Then the estimate follows"),
		"d":    {ID: "d", Type: "display_math", Content: []*paperdoc.Span{{Type: "math", Node: new("m")}}},
		"m":    {ID: "m", Type: "math", MathML: new(aligned(markup.MaxKeptRows + 1))},
		"p3":   para("p3", "Closing words after the display."),
	}
	e := headTestExporter(nodes)
	e.ctx.Math = &typstmath.MathWriter{}
	e.ctx.Parents = core.NewParents(map[string]string{"hp": "pr", "p2": "pr", "d": "pr", "p3": "pr", "pr": "root"})
	got := renderNodeOnly(e.ctx, core.Env{}, "pr")
	if !strings.HasPrefix(got, "#proof(qed: false)[We have a bound.") {
		t.Errorf("proof = %q, want the first part head-full and markless", got)
	}
	second := strings.Index(got, "#proof(head: false)[")
	if second < 0 || strings.Count(got, "#proof(") != 2 {
		t.Fatalf("proof = %q, want exactly two parts, the second headless", got)
	}
	if !strings.Contains(got[second:], "Closing words after the display.]") {
		t.Errorf("proof = %q, want the closing words in the second part, with its end mark", got)
	}
	if strings.Contains(got[:second], "Closing words") {
		t.Errorf("proof = %q, want nothing after the display in the first part", got)
	}
	// The same display at one row per formula (papers6/1525's shape: a run of
	// consecutive displays, each one row) splits too: tallness is the group's.
	group := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"pr"}},
		"pr":   {ID: "pr", Type: "proof"},
		"hp":   para("hp", "Proof. We have a bound."),
		"p3":   para("p3", "Closing words after the display."),
	}
	children := []string{"hp"}
	parents := map[string]string{"hp": "pr", "pr": "root", "p3": "pr"}
	for i := 0; i < markup.MaxKeptRows+1; i++ {
		did := "d" + string(rune('a'+i))
		mid := "m" + string(rune('a'+i))
		children = append(children, did)
		parents[did] = "pr"
		// One align instance recorded as one display per row: the same entity.
		semantics := &paperdoc.Semantics{Environment: new("align"), Entity: new(int64(7))}
		group[did] = &paperdoc.Node{ID: did, Type: "display_math", Semantics: semantics,
			Content: []*paperdoc.Span{{Type: "math", Node: new(mid)}}}
		group[mid] = &paperdoc.Node{ID: mid, Type: "math", MathML: new(blockX)}
	}
	children = append(children, "p3")
	group["pr"].Children = children
	ge := headTestExporter(group)
	ge.ctx.Math = &typstmath.MathWriter{}
	ge.ctx.Parents = core.NewParents(parents)
	got = renderNodeOnly(ge.ctx, core.Env{}, "pr")
	if strings.Count(got, "#proof(") != 2 || !strings.Contains(got, "#proof(head: false)[") {
		t.Errorf("grouped tall display = %q, want the proof split at the display run", got)
	}
}

// A continued part of a heading-interrupted proof (papers6/1525's second part:
// it opens after a display and a paragraph, then carries the tall display)
// splits at the display too: one headless block holding the whole display
// trips the tag builder when a page breaks inside it.
func TestContinuedProofWithTallDisplaySplitsAtTheDisplay(t *testing.T) {
	aligned := func(rows int) string {
		var mathml strings.Builder
		mathml.WriteString(`<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="aligned">`)
		for range rows {
			mathml.WriteString(`<mtr><mtd><mi>x</mi></mtd><mtd><mo>=</mo></mtd><mtd><mi>y</mi></mtd></mtr>`)
		}
		mathml.WriteString(`</mtable></math>`)
		return mathml.String()
	}
	para := func(id, value string) *paperdoc.Node {
		return &paperdoc.Node{ID: id, Type: "paragraph", Children: []string{},
			Content: []*paperdoc.Span{{Type: "text", Text: new(value)}}}
	}
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"pr", "pr2"}},
		"pr":   {ID: "pr", Type: "proof", Children: []string{"hp"}},
		"hp":   para("hp", "Proof. We have a bound."),
		"pr2":  {ID: "pr2", Type: "proof", Continues: new("pr"), Children: []string{"p2", "d", "p3"}},
		"p2":   para("p2", "Then the estimate follows"),
		"d":    {ID: "d", Type: "display_math", Content: []*paperdoc.Span{{Type: "math", Node: new("m")}}},
		"m":    {ID: "m", Type: "math", MathML: new(aligned(markup.MaxKeptRows + 1))},
		"p3":   para("p3", "Closing words after the display."),
	}
	e := headTestExporter(nodes)
	e.ctx.Math = &typstmath.MathWriter{}
	e.ctx.Parents = core.NewParents(map[string]string{"hp": "pr", "p2": "pr2", "d": "pr2", "p3": "pr2", "pr": "root", "pr2": "root"})
	got := renderNodeOnly(e.ctx, core.Env{}, "pr2")
	if !strings.HasPrefix(got, "#proof(head: false, qed: false)[Then the estimate follows") {
		t.Errorf("continued proof = %q, want a headless markless first part", got)
	}
	second := strings.Index(got, "#proof(head: false)[$")
	if second < 0 || strings.Count(got, "#proof(") != 2 {
		t.Fatalf("continued proof = %q, want exactly two headless parts split at the display", got)
	}
	if !strings.Contains(got[second:], "Closing words after the display.]") {
		t.Errorf("continued proof = %q, want the closing words in the second part, with its end mark", got)
	}
}

// A tag set as a formula (\tag{$P$}) prints the formula in its parentheses, as LaTeX does; its label still
// knows the tag's text (papers2/0267).
func TestTagSetAsAFormulaPrintsIt(t *testing.T) {
	letter := "<math xmlns=\"http://www.w3.org/1998/Math/MathML\"><mi>𝑃</mi></math>"
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"d"}},
		"d": {ID: "d", Type: "display_math", Content: []*paperdoc.Span{
			{Type: "text", Text: new("(")}, {Type: "math", Node: new("p")}, {Type: "text", Text: new(")")}, {Type: "math", Node: new("m")},
		}},
		"m": {ID: "m", Type: "math", MathML: new(blockX)},
		"p": {ID: "p", Type: "math", MathML: new(letter)},
	}
	e := headTestExporter(nodes)
	e.ctx.Math = &typstmath.MathWriter{}
	if got, want := renderNodeOnly(e.ctx, core.Env{}, "d"), "#math.equation(block: true, numbering: _ => box[($P$)], $x$)"; got != want {
		t.Errorf("display = %q, want %q", got, want)
	}
	nodes["d"].Content = []*paperdoc.Span{{Type: "text", Text: new("(P)")}, {Type: "math", Node: new("m")}}
	if got, want := renderNodeOnly(e.ctx, core.Env{}, "d"), "#math.equation(block: true, numbering: _ => \"(P)\", $x$)"; got != want {
		t.Errorf("display = %q, want %q", got, want)
	}
}
