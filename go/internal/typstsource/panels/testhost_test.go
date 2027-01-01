package panels

import (
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	"github.com/sarielhp/relatex/internal/typstsource/text"
)

var (
	testEmpty      string
	testImageType  = string([]byte{105, 109, 97, 103, 101})
	testWidthLabel = string([]byte{119, 105, 100, 116, 104, 58, 32})
	testPt         = string([]byte{112, 116})
	testPercent    = string([]byte{49, 48, 48, 37})
	testSpace      = string([]byte{32})
)

type exporter struct {
	core.Renderer // the render methods these tests never reach
	ctx           *core.Ctx
	env           core.Env
	writtenImages map[string]string
	page          pagesetup.PageSetup
	parents       map[string]string
}

func (e *exporter) panelCtx() *core.Ctx {
	ctx := core.New(e.ctx.Doc, e)
	ctx.Page = e.page
	ctx.Floats = e
	return ctx
}

func (e *exporter) facts() *Facts {
	return &Facts{
		HeadSkip: func(string) int { return 0 },
		Page:     e.page,
		ParentID: func(id string) (string, bool) {
			parent, ok := e.parents[id]
			return parent, ok
		},
	}
}

func (e *exporter) panelRows(parts []*paperdoc.Node, index int, skipID string) ([][]*FloatPanel, int, bool) {
	return PanelRows(e.panelCtx(), e.env, e.facts(), parts, index, skipID)
}

func (e *exporter) panelGrid(row []*FloatPanel) string {
	return PanelGrid(e.panelCtx(), e.env, e.facts(), row)
}

func (e *exporter) miniPanelBlocks(parts []*paperdoc.Node, index int, skipID string) ([]string, int, bool) {
	return MiniPanelBlocks(e.panelCtx(), e.env, e.facts(), parts, index, skipID)
}

func (e *exporter) miniSubcapPara(node *paperdoc.Node) bool {
	return miniSubcapPara(e.env, e.facts(), node)
}

func (e *exporter) Render(_ *core.Ctx, _ string, _ core.Env) string { return testEmpty }

func (e *exporter) Inline(_ *core.Ctx, spans []*paperdoc.Span, _ string, _ int, _ core.Env) string {
	var builder strings.Builder
	for _, span := range spans {
		switch span.Type {
		case testImageType:
			builder.WriteString(e.Image(nil, span))
		default:
			builder.WriteString(text.PtrText(span.Text))
		}
	}
	return builder.String()
}

func (e *exporter) InlineRun(_ *core.Ctx, _ *paperdoc.Span, _ string, _ core.Env) string {
	return testEmpty
}
func (e *exporter) MathRun(_ *core.Ctx, _ *paperdoc.Span, _ core.Env) string { return testEmpty }
func (e *exporter) LinkedFormula(_ *core.Ctx, _ *paperdoc.Span, _ string, _ core.Env) string {
	return testEmpty
}
func (e *exporter) Nested(render func() string) string    { return render() }
func (e *exporter) Scoped(line string) string             { return line }
func (e *exporter) Anchors(_ *paperdoc.Node) string       { return testEmpty }
func (e *exporter) AnchorsOf(_ []string, _ string) string { return testEmpty }
func (e *exporter) Image(_ *core.Ctx, span *paperdoc.Span) string {
	width := text.RubyRound(geometry.SPToBP(float64(*span.WidthSP)))
	formatted, err := canonjson.Marshal(width)
	switch err {
	case nil:
	default:
		return testEmpty
	}
	widthArg := testWidthLabel + string(formatted) + testPt
	if width > e.TextWidthPt() {
		widthArg = testWidthLabel + testPercent
	}
	name := testEmpty
	key, err := canonjson.Marshal([]any{*span.Asset, span.Placement})
	switch err {
	case nil:
		name = e.writtenImages[string(key)]
	default:
	}
	return name + testSpace + widthArg
}

func (e *exporter) TextWidthPt() float64 { return e.page.TextWidthOrDefault() }

func (e *exporter) Paragraph(_ *core.Ctx, node *paperdoc.Node, env core.Env) string {
	return e.Inline(nil, node.Content, node.ID, 0, env)
}

// ParentFloatedIn and WholeTableReserveFor complete the test host as the floats unit: no table stands among wide
// floats here.
func (e *exporter) BeginPass() {}

func (e *exporter) ParentFloatedIn(string, string, core.Env) bool { return false }

func (e *exporter) WholeTableReserveFor(string, core.Env) float64 { return 0 }

func (e *exporter) WideFloatOptions(node *paperdoc.Node) string {
	column := e.page.ColumnWidthPt()
	widest := 0.0
	for _, id := range node.Children {
		child, ok := e.ctx.Doc.Nodes[id]
		if ok {
			for _, span := range child.Content {
				switch span.WidthSP {
				case nil:
				default:
					width := text.RubyRound(geometry.SPToBP(float64(*span.WidthSP)))
					widest = max(widest, width)
				}
			}
		}
	}
	if widest > column*1.25 {
		return string([]byte{112, 97, 114, 101, 110, 116})
	}
	return testEmpty
}
