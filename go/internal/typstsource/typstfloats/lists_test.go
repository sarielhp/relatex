package typstfloats

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/typstsource/typstinline"
)

// listTestRenderer renders model spans and nodes compactly for the list tests: text by
// runes, a math span by its printed text in dollars, a display by "$display$".
type listTestRenderer struct{}

func (listTestRenderer) Render(c *core.Ctx, id string, env core.Env) string {
	node := c.Node(id)
	switch node.Type {
	case "paragraph":
		return listTestRenderer{}.Inline(c, node.Content, id, 0, env)
	case "display_math":
		return "$display$"
	default:
		return node.Type
	}
}

func (listTestRenderer) Inline(c *core.Ctx, spans []*paperdoc.Span, _ string, skip int, _ core.Env) string {
	var builder strings.Builder
	for _, span := range spans {
		if skip > 0 {
			if span.Type == "text" {
				length := len([]rune(*span.Text))
				if skip >= length {
					skip -= length
					continue
				}
				text := []rune(*span.Text)[skip:]
				skip = 0
				builder.WriteString(string(text))
				continue
			}
			skip--
			continue
		}
		switch span.Type {
		case "text":
			builder.WriteString(*span.Text)
		case "math":
			builder.WriteString("$" + c.MathText(span) + "$")
		}
	}
	return builder.String()
}

func (listTestRenderer) InlineRun(*core.Ctx, *paperdoc.Span, string, core.Env) string { return "" }
func (listTestRenderer) MathRun(*core.Ctx, *paperdoc.Span, core.Env) string           { return "" }
func (listTestRenderer) LinkedFormula(*core.Ctx, *paperdoc.Span, string, core.Env) string {
	return ""
}
func (listTestRenderer) RenderNodes(c *core.Ctx, ids []string, env core.Env) string {
	parts := make([]string, len(ids))
	for index, id := range ids {
		parts[index] = c.Render(id, env)
	}
	return strings.Join(parts, "\n\n")
}
func (listTestRenderer) Paragraph(c *core.Ctx, node *paperdoc.Node, env core.Env) string {
	return listTestRenderer{}.Inline(c, node.Content, node.ID, 0, env)
}
func (listTestRenderer) Image(*core.Ctx, *paperdoc.Span) string              { return "" }
func (listTestRenderer) Footnote(*core.Ctx, *paperdoc.Node, core.Env) string { return "" }

func listText(value string) *string { return &value }

func listSpanText(nodeID string, text string) *paperdoc.Span {
	return &paperdoc.Span{Type: "text", Text: listText(text), ID: listText(nodeID)}
}

func listSpanMath(nodeID string) *paperdoc.Span {
	return &paperdoc.Span{Type: "math", Node: listText(nodeID), ID: listText(nodeID + "span")}
}

func listParagraph(id string, spans ...*paperdoc.Span) *paperdoc.Node {
	return &paperdoc.Node{ID: id, Type: "paragraph", Content: spans}
}

func listMathNode(id, formula, mathml string) *paperdoc.Node {
	return &paperdoc.Node{ID: id, Type: "math", FormulaTeX: map[string]any{"text": formula}, MathML: listText(mathml)}
}

func listOutput(t *testing.T, nodes map[string]*paperdoc.Node, itemIDs ...string) string {
	t.Helper()
	nodes["root"] = &paperdoc.Node{ID: "root", Type: "document", Children: []string{"l"}}
	nodes["l"] = &paperdoc.Node{ID: "l", Type: "unordered_list", Children: itemIDs}
	ctx := core.New(core.DocFacts{Nodes: nodes}, listTestRenderer{})
	Install(ctx)
	return List(ctx, core.Env{}, nodes["l"])
}

// A labelled item prints its label once as the marker with no default bullet and keeps
// its body text; ordinary items beside it keep a bullet, and an all-ordinary list keeps
// Typst's own marker.
func TestListExplicitLabelsPrintAsMarker(t *testing.T) {
	plainMath := "<math><mi>x</mi></math>"
	mathNode := func(id string) *paperdoc.Node { return listMathNode(id, "x", plainMath) }
	tests := []struct {
		name  string
		item  *paperdoc.Node
		nodes map[string]*paperdoc.Node
		want  string
	}{
		{
			name: "text label span before math (papers/0185)",
			item: &paperdoc.Node{ID: "i1", Type: "list_item", Children: []string{"p1"}},
			nodes: map[string]*paperdoc.Node{
				"p1": listParagraph("p1", listSpanText("s1", "(C1) "), listSpanMath("m1"), listSpanText("s2", " body")),
				"m1": mathNode("m1"),
			},
			want: "#list(marker: none, [(C1) $x$ body])",
		},
		{
			name: "code label before math (papers6/1404)",
			item: &paperdoc.Node{ID: "i1", Type: "list_item", Children: []string{"p1"}},
			nodes: map[string]*paperdoc.Node{
				"p1": listParagraph("p1", listSpanText("s1", "(CP1) "), listSpanMath("m1"), listSpanText("s2", " body")),
				"m1": mathNode("m1"),
			},
			want: "#list(marker: none, [(CP1) $x$ body])",
		},
		{
			name: "colon label as its own span (papers/0201)",
			item: &paperdoc.Node{ID: "i1", Type: "list_item", Children: []string{"p1"}},
			nodes: map[string]*paperdoc.Node{
				"p1": listParagraph("p1", listSpanText("s1", " (i):"), listSpanText("s2", " There is no")),
			},
			want: "#list(marker: none, [(i): There is no])",
		},
		{
			name: "letter label in text (papers2/0232)",
			item: &paperdoc.Node{ID: "i1", Type: "list_item", Children: []string{"p1"}},
			nodes: map[string]*paperdoc.Node{
				"p1": listParagraph("p1", listSpanText("s1", "(a) By (b), if")),
			},
			want: `#enum(numbering: "(a)", start: 1, [By (b), if])`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			nodes := test.nodes
			nodes["i1"] = test.item
			if got := listOutput(t, nodes, "i1"); got != test.want {
				t.Errorf("list = %q, want %q", got, test.want)
			}
		})
	}

	t.Run("ordinary item keeps bullet", func(t *testing.T) {
		nodes := map[string]*paperdoc.Node{
			"i1": {ID: "i1", Type: "list_item", Children: []string{"p1"}},
			"p1": listParagraph("p1", listSpanText("s1", "plain")),
		}
		if got, want := listOutput(t, nodes, "i1"), "#list([plain])"; got != want {
			t.Errorf("list = %q, want %q", got, want)
		}
	})

	t.Run("mixed list keeps the ordinary bullet", func(t *testing.T) {
		nodes := map[string]*paperdoc.Node{
			"i1": {ID: "i1", Type: "list_item", Children: []string{"p1"}},
			"p1": listParagraph("p1", listSpanText("s1", "(C1) body")),
			"i2": {ID: "i2", Type: "list_item", Children: []string{"p2"}},
			"p2": listParagraph("p2", listSpanText("s2", "plain")),
		}
		if got, want := listOutput(t, nodes, "i1", "i2"),
			"#list(marker: none, [(C1) body], [• plain])"; got != want {
			t.Errorf("list = %q, want %q", got, want)
		}
	})
}

// An item whose explicit label is a paragraph of its own before a display (papers2/0232:
// "(d)" then the display) prints that label as its marker, not its default bullet.
func TestListLabelAloneBeforeDisplayIsMarker(t *testing.T) {
	nodes := map[string]*paperdoc.Node{
		"i1": {ID: "i1", Type: "list_item", Children: []string{"p1", "d1"}},
		"p1": listParagraph("p1", listSpanText("s1", "(d)")),
		"d1": {ID: "d1", Type: "display_math", Content: []*paperdoc.Span{listSpanMath("m1")}},
		"m1": listMathNode("m1", "x", "<math><mi>x</mi></math>"),
	}
	if got, want := listOutput(t, nodes, "i1"), "#list(marker: none, [(d) $display$])"; got != want {
		t.Errorf("list = %q, want %q", got, want)
	}
}

// A math-form label alone in its paragraph before a display (the papers2/0232 "(d)"
// shape) is the item's marker too: no bullet and the label once.
func TestListMathLabelAloneBeforeDisplayIsMarker(t *testing.T) {
	nodes := map[string]*paperdoc.Node{
		"i1": {ID: "i1", Type: "list_item", Children: []string{"p1", "d1"}},
		"p1": listParagraph("p1", listSpanMath("m1")),
		"d1": {ID: "d1", Type: "display_math", Content: []*paperdoc.Span{listSpanMath("m2")}},
		"m1": listMathNode("m1", `(\mathrm{a})`, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mo>(</mo><mi mathvariant="normal">a</mi><mo>)</mo></math>`),
		"m2": listMathNode("m2", "x", "<math><mi>x</mi></math>"),
	}
	if got, want := listOutput(t, nodes, "i1"), "#list(marker: none, [$(a)$\n\n$display$])"; got != want {
		t.Errorf("list = %q, want %q", got, want)
	}
}

// A label set as a formula (papers6/0764: spans [math "(\mathrm{a})", text " ", math body])
// prints its label once, no bullet, and keeps the body math.
func TestListMathLabelIsMarker(t *testing.T) {
	nodes := map[string]*paperdoc.Node{
		"i1": {ID: "i1", Type: "list_item", Children: []string{"p1"}},
		"p1": listParagraph("p1",
			listSpanMath("m1"), listSpanText("s1", " "), listSpanMath("m2")),
		"m1": listMathNode("m1", `(\mathrm{a})`, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mo lspace="0" rspace="0" stretchy="false">(</mo><mi mathvariant="normal">a</mi><mo lspace="0" rspace="0" stretchy="false">)</mo></math>`),
		"m2": listMathNode("m2", `\mathcal{T}=\mathrm{add}(\mathcal{T}).`, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝒯</mi><mo lspace="0.278em" rspace="0.278em">=</mo><mrow><mi mathvariant="normal">a</mi><mi mathvariant="normal">d</mi><mi mathvariant="normal">d</mi></mrow><mo lspace="0" rspace="0" stretchy="false">(</mo><mi>𝒯</mi><mo lspace="0" rspace="0" stretchy="false">)</mo><mo lspace="0" rspace="0">.</mo></math>`),
	}
	got := listOutput(t, nodes, "i1")
	if want := "#list(marker: none, [$(a)$ $T=add(T).$])"; got != want {
		t.Errorf("list = %q, want %q", got, want)
	}
	if !strings.Contains(got, "T=add(T).") {
		t.Errorf("list = %q, body math is lost", got)
	}
}

// A parenthesised word opening an ordinary item is the item's text, not an explicit
// label: the model records no label for it, so it keeps its bullet, even when its
// letters are all roman-numeral letters or one letter is roman.
func TestListParenthesisedWordKeepsBullet(t *testing.T) {
	for _, word := range []string{"(civil)", "(ill)", "(mix)", "(Note)"} {
		t.Run(word, func(t *testing.T) {
			nodes := map[string]*paperdoc.Node{
				"i1": {ID: "i1", Type: "list_item", Children: []string{"p1"}},
				"p1": listParagraph("p1", listSpanText("s1", word+" text")),
			}
			want := "#list([" + word + " text])"
			if got := listOutput(t, nodes, "i1"); got != want {
				t.Errorf("list = %q, want %q", got, want)
			}
		})
	}
}

// A math-form parenthesised word of roman-numeral letters is no label either: "(\mathrm{ill})"
// opening an item keeps its bullet, as the text form does.
func TestListMathParenthesisedWordKeepsBullet(t *testing.T) {
	for _, word := range []string{"ill", "civil", "mix"} {
		t.Run(word, func(t *testing.T) {
			nodes := map[string]*paperdoc.Node{
				"i1": {ID: "i1", Type: "list_item", Children: []string{"p1"}},
				"p1": listParagraph("p1", listSpanMath("m1"), listSpanText("s1", " text")),
				"m1": listMathNode("m1", `(\mathrm{`+word+`})`, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mo>(</mo><mi mathvariant="normal">`+word+`</mi><mo>)</mo></math>`),
			}
			if got := listOutput(t, nodes, "i1"); strings.Contains(got, "marker: none") {
				t.Errorf("list = %q: a roman-letter word is not a label", got)
			}
		})
	}
}

// floatDefectRenderer renders paragraphs, text, math, images (as Typst rectangles sized
// from the model span) and note references through the writer's real footnote writer.
type floatDefectRenderer struct{}

func (floatDefectRenderer) Render(c *core.Ctx, id string, env core.Env) string {
	node := c.Node(id)
	if node == nil {
		return ""
	}
	switch node.Type {
	case "paragraph":
		return floatDefectRenderer{}.Inline(c, node.Content, id, 0, env)
	case "display_math":
		return "$display$"
	default:
		return node.Type
	}
}

func (floatDefectRenderer) Inline(c *core.Ctx, spans []*paperdoc.Span, _ string, skip int, env core.Env) string {
	var builder strings.Builder
	for _, span := range spans {
		if span == nil {
			continue
		}
		if skip > 0 {
			if span.Type == "text" && span.Text != nil {
				runes := []rune(*span.Text)
				if skip >= len(runes) {
					skip -= len(runes)
					continue
				}
				builder.WriteString(string(runes[skip:]))
				skip = 0
				continue
			}
			skip--
			continue
		}
		switch span.Type {
		case "text":
			if span.Text != nil {
				builder.WriteString(*span.Text)
			}
		case "math":
			builder.WriteString("$" + c.MathText(span) + "$")
		case "image":
			width := floatDefectPoints(span.WidthSP)
			height := floatDefectPoints(span.HeightSP)
			builder.WriteString("#rect(width: " + width + ", height: " + height + ")")
		case "note_reference":
			target := ""
			if span.Target != nil {
				target = *span.Target
			}
			builder.WriteString(typstinline.Footnote(c, env, c.Node(target)))
		}
	}
	return builder.String()
}

func floatDefectPoints(value *int64) string {
	if value == nil {
		return strtext.FormatPoints(0)
	}
	return strtext.FormatPoints(geometry.SPToBP(float64(*value)))
}

func floatDefectRect(widthPt, heightPt float64) string {
	width := int64(widthPt * 65536)
	height := int64(heightPt * 65536)
	return "#rect(width: " + floatDefectPoints(&width) + ", height: " + floatDefectPoints(&height) + ")"
}

func (floatDefectRenderer) InlineRun(*core.Ctx, *paperdoc.Span, string, core.Env) string { return "" }
func (floatDefectRenderer) MathRun(*core.Ctx, *paperdoc.Span, core.Env) string           { return "" }
func (floatDefectRenderer) LinkedFormula(*core.Ctx, *paperdoc.Span, string, core.Env) string {
	return ""
}
func (floatDefectRenderer) RenderNodes(c *core.Ctx, ids []string, env core.Env) string {
	parts := make([]string, len(ids))
	for index, id := range ids {
		parts[index] = c.Render(id, env)
	}
	return strings.Join(parts, "\n\n")
}
func (floatDefectRenderer) Paragraph(c *core.Ctx, node *paperdoc.Node, env core.Env) string {
	return floatDefectRenderer{}.Inline(c, node.Content, node.ID, 0, env)
}
func (floatDefectRenderer) Image(*core.Ctx, *paperdoc.Span) string { return "" }
func (floatDefectRenderer) Footnote(c *core.Ctx, note *paperdoc.Node, env core.Env) string {
	return typstinline.Footnote(c, env, note)
}

func floatDefectNode(nodes map[string]*paperdoc.Node, id string, node *paperdoc.Node) *paperdoc.Node {
	node.ID = id
	nodes[id] = node
	return node
}

func floatDefectText(nodes map[string]*paperdoc.Node, id, text string) *paperdoc.Node {
	return floatDefectNode(nodes, id, &paperdoc.Node{
		Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &text}},
	})
}

func floatDefectCaption(nodes map[string]*paperdoc.Node, id, text string, sizeSP *int64) *paperdoc.Node {
	span := &paperdoc.Span{Type: "text", Text: &text}
	if sizeSP != nil {
		span.Style = &paperdoc.Style{SizeSP: sizeSP}
	}
	floatDefectNode(nodes, id+"Text", &paperdoc.Node{Type: "paragraph", Content: []*paperdoc.Span{span}})
	return floatDefectNode(nodes, id, &paperdoc.Node{Type: "float_caption", Children: []string{id + "Text"}})
}

func floatDefectImageParagraph(nodes map[string]*paperdoc.Node, id string, widthPt, heightPt float64) *paperdoc.Node {
	width := int64(widthPt * 65536)
	height := int64(heightPt * 65536)
	return floatDefectNode(nodes, id, &paperdoc.Node{
		Type: "paragraph", Content: []*paperdoc.Span{{Type: "image", WidthSP: &width, HeightSP: &height}},
	})
}

func floatDefectContext(page pagesetup.PageSetup, nodes map[string]*paperdoc.Node, rootChildren ...string) *core.Ctx {
	if _, ok := nodes["root"]; !ok {
		nodes["root"] = &paperdoc.Node{ID: "root", Type: "section", Children: rootChildren}
	}
	document := &paperdoc.Document{Root: "root", Nodes: nodes}
	ctx := core.New(core.DocFacts{Document: document, Nodes: nodes}, floatDefectRenderer{})
	ctx.Page = page
	ctx.NoteNumbers.Reset()
	Install(ctx)
	return ctx
}

func floatDefectPositionedFigure(nodes map[string]*paperdoc.Node, id string, extra, semanticsExtra map[string]any) *paperdoc.Node {
	body := floatDefectImageParagraph(nodes, id+"Body", 100, 320)
	caption := floatDefectCaption(nodes, id+"Caption", "Figure 1: A figure.", nil)
	node := &paperdoc.Node{Type: "figure_float", Children: []string{body.ID, caption.ID}, Extra: extra}
	if semanticsExtra != nil {
		node.Semantics = &paperdoc.Semantics{Extra: semanticsExtra}
	}
	return floatDefectNode(nodes, id, node)
}

func floatDefectCompileText(t *testing.T, source string) string {
	t.Helper()
	typst, err := exec.LookPath("typst")
	if err != nil {
		t.Skip("typst is not installed")
	}
	pdftotext, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext is not installed")
	}
	directory := t.TempDir()
	main := filepath.Join(directory, "main.typ")
	if writeErr := os.WriteFile(main, []byte(source), 0o644); writeErr != nil {
		t.Fatal(writeErr)
	}
	pdf := filepath.Join(directory, "main.pdf")
	if out, compileErr := exec.Command(typst, "compile", "--ignore-system-fonts", main, pdf).CombinedOutput(); compileErr != nil {
		t.Fatalf("typst compile: %v\n%s\nsource:\n%s", compileErr, out, source)
	}
	out, readErr := exec.Command(pdftotext, "-raw", pdf, "-").Output()
	if readErr != nil {
		t.Fatal(readErr)
	}
	return string(out)
}

func TestWideFloatOptionsRecordedPlacement(t *testing.T) {
	singlePage := pagesetup.PageSetup{Width: 612, Height: 792, Left: 54, Right: 54, Top: 54, Bottom: 54, Columns: 1, TextSize: 10, Pitch: 12}
	twoColumnPage := pagesetup.PageSetup{Width: 612, Height: 792, Left: 54, Right: 54, Top: 54, Bottom: 54, Columns: 2, Gutter: 12, TextSize: 10, Pitch: 12}

	recorded := []struct {
		name   string
		extra  map[string]any
		extraS map[string]any
	}{
		{"node extra here", map[string]any{"placement": "here"}, nil},
		{"node extra top", map[string]any{"placement": "top"}, nil},
		{"node extra bottom", map[string]any{"placement": "bottom"}, nil},
		{"node extra page", map[string]any{"placement": "page"}, nil},
		{"semantics extra here", nil, map[string]any{"placement": "here"}},
		{"latex float spec", map[string]any{"floatplacement": "htbp"}, nil},
		{"latex forced spec", map[string]any{"floatplacement": "!tbh"}, nil},
		{"nested tcolorbox float", map[string]any{"tcolorbox": map[string]any{"float": true, "floatplacement": "!tbh"}}, nil},
		{"nested semantics placement", map[string]any{"semantics": map[string]any{"placement": "page"}}, nil},
	}
	for _, test := range recorded {
		t.Run("single column "+test.name, func(t *testing.T) {
			nodes := map[string]*paperdoc.Node{}
			node := floatDefectPositionedFigure(nodes, "f", test.extra, test.extraS)
			ctx := floatDefectContext(singlePage, nodes, "f")
			if got := WideFloatOptions(ctx, node); got != ", placement: auto" {
				t.Fatalf("WideFloatOptions = %q, want placement auto", got)
			}
			out := Float(ctx, core.Env{}, node)
			if !strings.Contains(out, "kind: image, placement: auto") {
				t.Errorf("Float output has no placement auto:\n%s", out)
			}
		})
	}

	inversePlacement := []struct {
		name  string
		extra map[string]any
	}{
		{"no placement recorded", nil},
		{"unrelated extras", map[string]any{"note": "here", "caption": "top"}},
		{"placement disabled", map[string]any{"placement": ""}},
		{"placement none", map[string]any{"placement": "none"}},
	}
	for _, test := range inversePlacement {
		t.Run("single column inverse "+test.name, func(t *testing.T) {
			nodes := map[string]*paperdoc.Node{}
			node := floatDefectPositionedFigure(nodes, "f", test.extra, nil)
			ctx := floatDefectContext(singlePage, nodes, "f")
			if got := WideFloatOptions(ctx, node); got != "" {
				t.Fatalf("WideFloatOptions = %q, want none", got)
			}
			if out := Float(ctx, core.Env{}, node); strings.Contains(out, "placement:") {
				t.Errorf("Float output must not place the float:\n%s", out)
			}
		})
	}

	t.Run("single column inverse short image", func(t *testing.T) {
		nodes := map[string]*paperdoc.Node{}
		body := floatDefectImageParagraph(nodes, "body", 100, 100)
		caption := floatDefectCaption(nodes, "caption", "Figure 1: A figure.", nil)
		node := floatDefectNode(nodes, "f", &paperdoc.Node{
			Type: "figure_float", Children: []string{body.ID, caption.ID}, Extra: map[string]any{"placement": "here"},
		})
		ctx := floatDefectContext(singlePage, nodes, "f")
		if got := WideFloatOptions(ctx, node); got != "" {
			t.Fatalf("a short single-column image float got options %q", got)
		}
	})

	t.Run("two column non-image recorded placement", func(t *testing.T) {
		nodes := map[string]*paperdoc.Node{}
		body := floatDefectText(nodes, "body", "Text figure body.")
		caption := floatDefectCaption(nodes, "caption", "Figure 1: A text figure.", nil)
		node := floatDefectNode(nodes, "f", &paperdoc.Node{
			Type: "figure_float", Children: []string{body.ID, caption.ID}, Extra: map[string]any{"placement": "here"},
		})
		ctx := floatDefectContext(twoColumnPage, nodes, "f")
		if got := WideFloatOptions(ctx, node); got != ", placement: auto" {
			t.Fatalf("WideFloatOptions = %q, want placement auto", got)
		}
		if out := Float(ctx, core.Env{}, node); !strings.Contains(out, "#ltd-float(684pt, placement: auto)[") {
			t.Errorf("Float output has no placement auto:\n%s", out)
		}
	})

	t.Run("two column non-image table recorded placement", func(t *testing.T) {
		nodes := map[string]*paperdoc.Node{}
		body := floatDefectText(nodes, "body", "Table body text.")
		caption := floatDefectCaption(nodes, "caption", "Table 1: A text table.", nil)
		node := floatDefectNode(nodes, "t", &paperdoc.Node{
			Type: "table_float", Children: []string{body.ID, caption.ID}, Semantics: &paperdoc.Semantics{Extra: map[string]any{"placement": "bottom"}},
		})
		ctx := floatDefectContext(twoColumnPage, nodes, "t")
		if got := WideFloatOptions(ctx, node); got != ", placement: auto" {
			t.Fatalf("WideFloatOptions = %q, want placement auto", got)
		}
		if out := Float(ctx, core.Env{}, node); !strings.Contains(out, "#ltd-float(684pt, placement: auto)[") {
			t.Errorf("Float output has no placement auto:\n%s", out)
		}
	})

	t.Run("two column non-image inverse no placement", func(t *testing.T) {
		nodes := map[string]*paperdoc.Node{}
		body := floatDefectText(nodes, "body", "Text figure body.")
		caption := floatDefectCaption(nodes, "caption", "Figure 1: A text figure.", nil)
		node := floatDefectNode(nodes, "f", &paperdoc.Node{Type: "figure_float", Children: []string{body.ID, caption.ID}})
		ctx := floatDefectContext(twoColumnPage, nodes, "f")
		if got := WideFloatOptions(ctx, node); got != "" {
			t.Fatalf("WideFloatOptions = %q, want none", got)
		}
		if out := Float(ctx, core.Env{}, node); strings.Contains(out, "placement:") {
			t.Errorf("Float output must not place the float:\n%s", out)
		}
	})

	t.Run("two column short image with recorded placement stays in flow", func(t *testing.T) {
		nodes := map[string]*paperdoc.Node{}
		body := floatDefectImageParagraph(nodes, "body", 100, 100)
		caption := floatDefectCaption(nodes, "caption", "Figure 1: A figure.", nil)
		node := floatDefectNode(nodes, "f", &paperdoc.Node{
			Type: "figure_float", Children: []string{body.ID, caption.ID}, Extra: map[string]any{"placement": "here"},
		})
		ctx := floatDefectContext(twoColumnPage, nodes, "f")
		if got := WideFloatOptions(ctx, node); got != "" {
			t.Fatalf("a short two-column image float got options %q", got)
		}
	})
}

func TestFloatSingleImageHeightCap(t *testing.T) {
	page := pagesetup.PageSetup{Width: 300, Height: 300, Left: 20, Right: 20, Top: 20, Bottom: 20, Columns: 1, TextSize: 10, Pitch: 12}
	// Text height is 260pt; the 10pt caption on the 12pt pitch occupies one 12pt line, leaving 248pt.
	const wrappedPrefix = "#block(breakable: false)[#layout(size => { let b = ["
	const wrappedMiddle = "]; let m = measure(b, width: size.width); let lim = "
	const wrappedSuffix = "; if m.height > lim { let f = lim / m.height; scale(x: f * 100%, y: f * 100%, reflow: true, b) } else { b } })]"

	t.Run("tall image is capped under its caption", func(t *testing.T) {
		nodes := map[string]*paperdoc.Node{}
		body := floatDefectImageParagraph(nodes, "body", 100, 300)
		caption := floatDefectCaption(nodes, "caption", "Figure 1: A figure.", nil)
		node := floatDefectNode(nodes, "f", &paperdoc.Node{Type: "figure_float", Children: []string{body.ID, caption.ID}})
		ctx := floatDefectContext(page, nodes, "f")
		out := Float(ctx, core.Env{}, node)
		want := wrappedPrefix + floatDefectRect(100, 300) + wrappedMiddle + "248pt" + wrappedSuffix
		if !strings.Contains(out, want) {
			t.Fatalf("tall single-image float lacks the capped body:\nwant substring:\n%s\ngot:\n%s", want, out)
		}
	})

	t.Run("fitting image is unchanged", func(t *testing.T) {
		nodes := map[string]*paperdoc.Node{}
		body := floatDefectImageParagraph(nodes, "body", 100, 248)
		caption := floatDefectCaption(nodes, "caption", "Figure 1: A figure.", nil)
		node := floatDefectNode(nodes, "f", &paperdoc.Node{Type: "figure_float", Children: []string{body.ID, caption.ID}})
		ctx := floatDefectContext(page, nodes, "f")
		out := Float(ctx, core.Env{}, node)
		if strings.Contains(out, "#block(breakable: false)") || strings.Contains(out, "let lim") {
			t.Fatalf("a fitting figure was capped:\n%s", out)
		}
		if !strings.Contains(out, "#figure(\n  ["+floatDefectRect(100, 248)+"],\n") {
			t.Fatalf("fitting figure body changed:\n%s", out)
		}
	})

	t.Run("caption size is reserved in the limit", func(t *testing.T) {
		nodes := map[string]*paperdoc.Node{}
		body := floatDefectImageParagraph(nodes, "body", 100, 300)
		sizeSP := int64(16 * 65536)
		caption := floatDefectCaption(nodes, "caption", "Figure 1: A figure.", &sizeSP)
		node := floatDefectNode(nodes, "f", &paperdoc.Node{Type: "figure_float", Children: []string{body.ID, caption.ID}})
		ctx := floatDefectContext(page, nodes, "f")
		out := Float(ctx, core.Env{}, node)
		if !strings.Contains(out, "let lim = 240.87pt;") {
			t.Fatalf("16pt caption on the 12pt pitch leaves 240.87pt, got:\n%s", out)
		}
	})

	t.Run("blank text around one image is still capped", func(t *testing.T) {
		nodes := map[string]*paperdoc.Node{}
		width, height := int64(100*65536), int64(300*65536)
		space := " "
		image := &paperdoc.Span{Type: "image", WidthSP: &width, HeightSP: &height}
		body := floatDefectNode(nodes, "body", &paperdoc.Node{
			Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &space}, image},
		})
		caption := floatDefectCaption(nodes, "caption", "Figure 1: A figure.", nil)
		node := floatDefectNode(nodes, "f", &paperdoc.Node{Type: "figure_float", Children: []string{body.ID, caption.ID}})
		ctx := floatDefectContext(page, nodes, "f")
		out := Float(ctx, core.Env{}, node)
		if !strings.Contains(out, "let lim = 248pt;") {
			t.Fatalf("blank text beside the sole image prevented the cap:\n%s", out)
		}
	})

	t.Run("body text beside the image is not capped as one image", func(t *testing.T) {
		nodes := map[string]*paperdoc.Node{}
		width, height := int64(100*65536), int64(300*65536)
		label := "label"
		image := &paperdoc.Span{Type: "image", WidthSP: &width, HeightSP: &height}
		body := floatDefectNode(nodes, "body", &paperdoc.Node{
			Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &label}, image},
		})
		caption := floatDefectCaption(nodes, "caption", "Figure 1: A figure.", nil)
		node := floatDefectNode(nodes, "f", &paperdoc.Node{Type: "figure_float", Children: []string{body.ID, caption.ID}})
		ctx := floatDefectContext(page, nodes, "f")
		out := Float(ctx, core.Env{}, node)
		if strings.Contains(out, "#block(breakable: false)") {
			t.Fatalf("a mixed text-and-image body was capped:\n%s", out)
		}
	})

	t.Run("two images are not capped as one image", func(t *testing.T) {
		nodes := map[string]*paperdoc.Node{}
		width, height := int64(100*65536), int64(300*65536)
		body := floatDefectNode(nodes, "body", &paperdoc.Node{
			Type: "paragraph", Content: []*paperdoc.Span{
				{Type: "image", WidthSP: &width, HeightSP: &height},
				{Type: "image", WidthSP: &width, HeightSP: &height},
			},
		})
		caption := floatDefectCaption(nodes, "caption", "Figure 1: A figure.", nil)
		node := floatDefectNode(nodes, "f", &paperdoc.Node{Type: "figure_float", Children: []string{body.ID, caption.ID}})
		ctx := floatDefectContext(page, nodes, "f")
		out := Float(ctx, core.Env{}, node)
		if strings.Contains(out, "#block(breakable: false)") {
			t.Fatalf("a two-image body was capped:\n%s", out)
		}
	})

	t.Run("uncaptioned image limit is the whole text height", func(t *testing.T) {
		nodes := map[string]*paperdoc.Node{}
		body := floatDefectImageParagraph(nodes, "body", 100, 300)
		node := floatDefectNode(nodes, "f", &paperdoc.Node{Type: "figure_float", Children: []string{body.ID}})
		ctx := floatDefectContext(page, nodes, "f")
		out := Float(ctx, core.Env{}, node)
		if !strings.Contains(out, "let lim = 260pt;") {
			t.Fatalf("uncaptioned float did not reserve the whole text height:\n%s", out)
		}
	})

	t.Run("unnumbered caption float is capped too", func(t *testing.T) {
		nodes := map[string]*paperdoc.Node{}
		body := floatDefectImageParagraph(nodes, "body", 100, 300)
		caption := floatDefectCaption(nodes, "caption", "A figure without a head.", nil)
		node := floatDefectNode(nodes, "f", &paperdoc.Node{Type: "figure_float", Children: []string{body.ID, caption.ID}})
		ctx := floatDefectContext(page, nodes, "f")
		out := Float(ctx, core.Env{}, node)
		if !strings.Contains(out, "numbering: none") || !strings.Contains(out, "let lim = 248pt;") {
			t.Fatalf("unnumbered caption float not capped:\n%s", out)
		}
	})

	t.Run("page without a recorded height is not capped", func(t *testing.T) {
		nodes := map[string]*paperdoc.Node{}
		body := floatDefectImageParagraph(nodes, "body", 100, 300)
		caption := floatDefectCaption(nodes, "caption", "Figure 1: A figure.", nil)
		node := floatDefectNode(nodes, "f", &paperdoc.Node{Type: "figure_float", Children: []string{body.ID, caption.ID}})
		ctx := floatDefectContext(pagesetup.PageSetup{TextSize: 10}, nodes, "f")
		out := Float(ctx, core.Env{}, node)
		if strings.Contains(out, "#block(breakable: false)") {
			t.Fatalf("a page with no recorded height was capped:\n%s", out)
		}
	})

	widePage := pagesetup.PageSetup{Width: 612, Height: 300, Left: 50, Right: 50, Top: 20, Bottom: 20, Columns: 2, Gutter: 12, TextSize: 10, Pitch: 12}
	t.Run("wide image scales to the text width before capping", func(t *testing.T) {
		nodes := map[string]*paperdoc.Node{}
		body := floatDefectImageParagraph(nodes, "body", 520, 260)
		caption := floatDefectCaption(nodes, "caption", "Figure 1: A wide figure.", nil)
		node := floatDefectNode(nodes, "f", &paperdoc.Node{Type: "figure_float", Children: []string{body.ID, caption.ID}})
		ctx := floatDefectContext(widePage, nodes, "f")
		out := Float(ctx, core.Env{}, node)
		if !strings.Contains(out, `scope: "parent"`) || !strings.Contains(out, "let lim = 248pt;") {
			t.Fatalf("a 520pt image in a 512pt text block displays 256pt > 248pt and must be capped:\n%s", out)
		}
	})

	t.Run("wide image fitting after text-width scaling is unchanged", func(t *testing.T) {
		nodes := map[string]*paperdoc.Node{}
		body := floatDefectImageParagraph(nodes, "body", 520, 240)
		caption := floatDefectCaption(nodes, "caption", "Figure 1: A wide figure.", nil)
		node := floatDefectNode(nodes, "f", &paperdoc.Node{Type: "figure_float", Children: []string{body.ID, caption.ID}})
		ctx := floatDefectContext(widePage, nodes, "f")
		out := Float(ctx, core.Env{}, node)
		if strings.Contains(out, "#block(breakable: false)") {
			t.Fatalf("a wide image displaying 236.3pt <= 248pt was capped:\n%s", out)
		}
	})

	t.Run("finite page height is not capped", func(t *testing.T) {
		nodes := map[string]*paperdoc.Node{}
		body := floatDefectImageParagraph(nodes, "body", 100, 247)
		caption := floatDefectCaption(nodes, "caption", "Figure 1: A figure.", nil)
		node := floatDefectNode(nodes, "f", &paperdoc.Node{Type: "figure_float", Children: []string{body.ID, caption.ID}})
		ctx := floatDefectContext(page, nodes, "f")
		out := Float(ctx, core.Env{}, node)
		if strings.Contains(out, "#block(breakable: false)") {
			t.Fatalf("a 247pt image below the 248pt limit was capped:\n%s", out)
		}
	})
}

func floatDefectOrderedList(t *testing.T, texts ...string) string {
	t.Helper()
	nodes := map[string]*paperdoc.Node{}
	itemIDs := []string{}
	for index, text := range texts {
		id := "i" + strconv.Itoa(index)
		paragraphID := "p" + strconv.Itoa(index)
		itemIDs = append(itemIDs, id)
		nodes[id] = &paperdoc.Node{ID: id, Type: "list_item", Children: []string{paragraphID}}
		nodes[paragraphID] = listParagraph(paragraphID, listSpanText("s"+strconv.Itoa(index), text))
	}
	nodes["root"] = &paperdoc.Node{ID: "root", Type: "document", Children: []string{"l"}}
	nodes["l"] = &paperdoc.Node{ID: "l", Type: "ordered_list", Children: itemIDs}
	ctx := core.New(core.DocFacts{Nodes: nodes}, listTestRenderer{})
	Install(ctx)
	return List(ctx, core.Env{}, nodes["l"])
}

func TestOrderedListPreservesRecordedLabels(t *testing.T) {
	tests := []struct {
		name  string
		items []string
		want  string
	}{
		{
			name:  "consecutive explicit labels stay an enum",
			items: []string{"1. First", "2. Second"},
			want:  `#enum(numbering: "1.", start: 1, [First], [Second])`,
		},
		{
			name:  "default unlabelled ordered list stays an enum",
			items: []string{"First", "Second"},
			want:  `#enum(numbering: "1.", start: 1, [First], [Second])`,
		},
		{
			name:  "consecutive roman labels stay an enum",
			items: []string{"(i) First", "(ii) Second"},
			want:  `#enum(numbering: "(i)", start: 1, [First], [Second])`,
		},
		{
			name:  "skipped labels preserve each marker",
			items: []string{"1. First", "3. Third"},
			want:  "#list(marker: none, [1. First], [3. Third])",
		},
		{
			name:  "reordered labels preserve each marker",
			items: []string{"2. Second", "1. First"},
			want:  "#list(marker: none, [2. Second], [1. First])",
		},
		{
			name:  "skipped roman labels preserve each marker",
			items: []string{"(i) First", "(iii) Third"},
			want:  "#list(marker: none, [(i) First], [(iii) Third])",
		},
		{
			name:  "mixed label forms preserve each marker",
			items: []string{"a. First", "(b) Second"},
			want:  "#list(marker: none, [a. First], [(b) Second])",
		},
		{
			name:  "recorded labels mixed with an unlabelled item preserve both",
			items: []string{"1. First", "2. Second", "Unlabelled third"},
			want:  "#list(marker: none, [1. First], [2. Second], [Unlabelled third])",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := floatDefectOrderedList(t, test.items...)
			if got != test.want {
				t.Fatalf("List = %q, want %q", got, test.want)
			}
			if strings.Contains(test.want, "#list(marker: none") && strings.Contains(got, "#enum") {
				t.Errorf("non-consecutive or mixed labels must not renumber through #enum: %s", got)
			}
		})
	}

	t.Run("compiled skipped labels print their recorded markers", func(t *testing.T) {
		source := floatDefectOrderedList(t, "1. First", "3. Third")
		text := floatDefectCompileText(t, "#set page(width: 200pt, height: 200pt)\n#set text(size: 10pt)\n"+source+"\n")
		flat := strings.Join(strings.Fields(text), " ")
		if !strings.Contains(flat, "1. First") || !strings.Contains(flat, "3. Third") {
			t.Errorf("compiled list lost a recorded marker:\n%s\nsource:\n%s", text, source)
		}
		if strings.Contains(flat, "2. ") {
			t.Errorf("compiled list renumbered a skipped item:\n%s\nsource:\n%s", text, source)
		}
	})
}

func floatDefectNoteNodes(nodes map[string]*paperdoc.Node, caption string) (*paperdoc.Node, *paperdoc.Node) {
	number := "1"
	note := floatDefectNode(nodes, "note", &paperdoc.Node{Type: "note", Number: &number, Children: []string{"noteBody"}})
	noteText := "Note text."
	floatDefectNode(nodes, "noteBody", &paperdoc.Node{Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &noteText}}})
	bodyText := "Figure body."
	target := "note"
	body := floatDefectNode(nodes, "body", &paperdoc.Node{
		Type: "paragraph", Content: []*paperdoc.Span{
			{Type: "text", Text: &bodyText},
			{Type: "note_reference", Target: &target},
		},
	})
	var captionNode *paperdoc.Node
	if caption != "" {
		captionNode = floatDefectCaption(nodes, "caption", caption, nil)
	}
	float := &paperdoc.Node{Type: "figure_float"}
	if captionNode != nil {
		float.Children = []string{body.ID, captionNode.ID}
	} else {
		float.Children = []string{body.ID}
	}
	return floatDefectNode(nodes, "float", float), note
}

func TestFloatReleasesNotesAfterPlacedFigure(t *testing.T) {
	twoColumnPage := pagesetup.PageSetup{Width: 612, Height: 792, Left: 54, Right: 54, Top: 54, Bottom: 54, Columns: 2, Gutter: 12, TextSize: 10, Pitch: 12}

	shapes := []struct {
		name    string
		caption string
		options string
	}{
		{"numbered caption", "Figure 1: A figure.", "#ltd-float(684pt, placement: auto)["},
		{"unnumbered caption", "A figure without a head.", "#ltd-float(684pt, placement: auto)["},
		{"uncaptioned", "", "#ltd-float(684pt, placement: auto)["},
	}
	for _, shape := range shapes {
		t.Run(shape.name, func(t *testing.T) {
			nodes := map[string]*paperdoc.Node{}
			float, _ := floatDefectNoteNodes(nodes, shape.caption)
			float.Extra = map[string]any{"placement": "here"}
			ctx := floatDefectContext(twoColumnPage, nodes, "float")
			raw := Float(ctx, core.Env{}, float)
			if !strings.Contains(raw, shape.options) {
				t.Fatalf("placed figure has no placement auto:\n%s", raw)
			}
			if !strings.HasSuffix(raw, typstinline.FloatNotesRelease) {
				t.Fatalf("placed figure does not end with the note release mark:\n%q", raw)
			}
			if !strings.Contains(raw, typstinline.FloatNoteOpen) || !strings.Contains(raw, typstinline.FloatNoteClose) {
				t.Fatalf("the note inside the placed figure was not carried for release:\n%q", raw)
			}
			released := typstinline.ReleaseFloatNotes(raw)
			if strings.ContainsAny(released, typstinline.FloatNoteOpen+typstinline.FloatNoteClose+typstinline.FloatNotesRelease) {
				t.Fatalf("release left control marks:\n%q", released)
			}
			noteAt := strings.Index(released, "#place(hide[#footnote[Note text.] <fn-1>])")
			if noteAt < 0 {
				t.Fatalf("released note is missing:\n%s", released)
			}
			closing := strings.LastIndex(released[:noteAt], "\n)")
			if closing < 0 || strings.Index(released, "#figure(") > closing {
				t.Fatalf("the released note is not after the figure closing bracket:\n%s", released)
			}
			if !strings.Contains(released, "#footnote(<fn-1>)") {
				t.Fatalf("the figure lost the reference to its released note:\n%s", released)
			}
		})
	}

	t.Run("inverse unplaced figure keeps its footnote inline", func(t *testing.T) {
		nodes := map[string]*paperdoc.Node{}
		float, _ := floatDefectNoteNodes(nodes, "Figure 1: A figure.")
		ctx := floatDefectContext(twoColumnPage, nodes, "float")
		out := Float(ctx, core.Env{}, float)
		if strings.Contains(out, "placement:") {
			t.Fatalf("the unplaced figure unexpectedly floats:\n%s", out)
		}
		if strings.Contains(out, typstinline.FloatNotesRelease) || strings.Contains(out, typstinline.FloatNoteOpen) ||
			strings.Contains(out, "#place(hide") {
			t.Fatalf("an unplaced figure carried a deferred note:\n%q", out)
		}
		if !strings.Contains(out, "#footnote[Note text.]") {
			t.Fatalf("an unplaced figure lost its inline footnote:\n%s", out)
		}
	})

	t.Run("inverse outer page float owns the release mark", func(t *testing.T) {
		nodes := map[string]*paperdoc.Node{}
		float, _ := floatDefectNoteNodes(nodes, "Figure 1: A figure.")
		float.Extra = map[string]any{"placement": "here"}
		ctx := floatDefectContext(twoColumnPage, nodes, "float")
		out := Float(ctx, core.Env{PageFloat: true}, float)
		if strings.Contains(out, typstinline.FloatNotesRelease) {
			t.Fatalf("a nested figure inside an outer page float emitted its own release mark:\n%q", out)
		}
		if !strings.Contains(out, typstinline.FloatNoteOpen) {
			t.Fatalf("the outer page float did not carry its note:\n%q", out)
		}
	})

	t.Run("released note compiles and prints", func(t *testing.T) {
		nodes := map[string]*paperdoc.Node{}
		float, _ := floatDefectNoteNodes(nodes, "Figure 1: A figure.")
		float.Extra = map[string]any{"placement": "here"}
		ctx := floatDefectContext(twoColumnPage, nodes, "float")
		released := typstinline.ReleaseFloatNotes(Float(ctx, core.Env{}, float))
		source := columnFloatFunction(t) + "#set page(columns: 2, width: 360pt, height: 300pt, margin: 20pt)\n#set text(size: 10pt)\n" + released + "\n"
		text := floatDefectCompileText(t, source)
		flat := strings.Join(strings.Fields(text), " ")
		if !strings.Contains(flat, "Note text.") || !strings.Contains(flat, "Figure body.") {
			t.Errorf("compiled placed float did not print the released note:\n%s\nsource:\n%s", text, source)
		}
	})
}
