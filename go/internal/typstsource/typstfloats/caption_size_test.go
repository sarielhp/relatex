package typstfloats

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

type captionSizeRenderer struct{}

func (r captionSizeRenderer) Render(*core.Ctx, string, core.Env) string { return "BODY" }
func (r captionSizeRenderer) Inline(_ *core.Ctx, spans []*paperdoc.Span, _ string, skip int, _ core.Env) string {
	text := ""
	for _, span := range spans {
		if span.Text != nil {
			text += *span.Text
		}
	}
	runes := []rune(text)
	if skip > len(runes) {
		skip = len(runes)
	}
	return string(runes[skip:])
}
func (r captionSizeRenderer) InlineRun(*core.Ctx, *paperdoc.Span, string, core.Env) string { return "" }
func (r captionSizeRenderer) MathRun(*core.Ctx, *paperdoc.Span, core.Env) string           { return "" }
func (r captionSizeRenderer) LinkedFormula(*core.Ctx, *paperdoc.Span, string, core.Env) string {
	return ""
}
func (r captionSizeRenderer) RenderNodes(_ *core.Ctx, ids []string, _ core.Env) string {
	return "NODES(" + strings.Join(ids, ",") + ")"
}
func (r captionSizeRenderer) Paragraph(*core.Ctx, *paperdoc.Node, core.Env) string { return "BODY" }
func (r captionSizeRenderer) Image(*core.Ctx, *paperdoc.Span) string               { return "" }
func (r captionSizeRenderer) Footnote(*core.Ctx, *paperdoc.Node, core.Env) string  { return "" }

func captionSizeFloat(t *testing.T, sizeSP int64) string {
	t.Helper()
	body := "BODY"
	capText := "Figure 1: Results."
	captionStyle := &paperdoc.Style{SizeSP: &sizeSP}
	nodes := map[string]*paperdoc.Node{
		"float": {ID: "float", Type: "figure_float", Children: []string{"body", "cap"}},
		"body":  {ID: "body", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &body}}},
		"cap":   {ID: "cap", Type: "float_caption", Children: []string{"capText"}},
		"capText": {ID: "capText", Type: "paragraph", Content: []*paperdoc.Span{{
			Type: "text", Text: &capText, Style: captionStyle,
		}}},
	}
	ctx := core.New(core.DocFacts{Nodes: nodes}, captionSizeRenderer{})
	ctx.Page.TextSize = 9.96 // 10 TeX pt, rounded as the model records it
	Install(ctx)
	return Float(ctx, core.Env{}, nodes["float"])
}

const (
	captionSizeDirective = "#show figure.where(kind: image): set figure(numbering: \"1\")\n"
	captionSizeElement   = "#figure(\n  [BODY],\n  caption: [Results.],\n  kind: image,\n)"
)

// A float caption recorded smaller than the body (IEEEtran's 8pt caption on a 10pt body) is set
// in its recorded size; a caption at the body size is left alone. This drives Float and checks
// the emitted figure markup.
func TestFloatCaptionUsesRecordedSize(t *testing.T) {
	small := captionSizeFloat(t, 524288) // 8 TeX pt
	wantSmall := captionSizeDirective + "#[\n#show figure.caption: set text(size: 7.97pt)\n" + captionSizeElement + "]"
	if small != wantSmall {
		t.Fatalf("8pt caption float:\ngot:\n%s\nwant:\n%s", small, wantSmall)
	}
	body := captionSizeFloat(t, 655360) // 10 TeX pt, same as body
	wantBody := captionSizeDirective + captionSizeElement
	if body != wantBody {
		t.Fatalf("body-size caption float changed:\ngot:\n%s\nwant:\n%s", body, wantBody)
	}
}

// A caption with several paragraphs and no recognized head takes the fallback path: its recorded
// size still applies, its text is scoped apart from the float body, and the body renders as one
// slice (the renderer's cross-node passes see it whole).
func TestUnrecognizedCaptionSizeScope(t *testing.T) {
	sizeSP := int64(524288)
	textA, textB := "Alpha.", "Beta."
	nodes := map[string]*paperdoc.Node{
		"float": {ID: "float", Type: "figure_float", Children: []string{"body", "body2", "cap"}},
		"body":  {ID: "body", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &textA}}},
		"body2": {ID: "body2", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &textB}}},
		"cap":   {ID: "cap", Type: "float_caption", Children: []string{"capA", "capB"}},
		"capA": {ID: "capA", Type: "paragraph", Content: []*paperdoc.Span{{
			Type: "text", Text: &textA, Style: &paperdoc.Style{SizeSP: &sizeSP},
		}}},
		"capB": {ID: "capB", Type: "paragraph", Content: []*paperdoc.Span{{
			Type: "text", Text: &textB, Style: &paperdoc.Style{SizeSP: &sizeSP},
		}}},
	}
	ctx := core.New(core.DocFacts{Nodes: nodes}, captionSizeRenderer{})
	ctx.Page.TextSize = 9.96
	Install(ctx)
	got := Float(ctx, core.Env{}, nodes["float"])
	want := "NODES(body,body2)\n\n#[\n#set text(size: 7.97pt)\nNODES(capA,capB)]"
	if got != want {
		t.Fatalf("fallback caption float:\ngot:\n%s\nwant:\n%s", got, want)
	}
}
