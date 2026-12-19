package typstheadings

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/typstsource/typstinline"
)

type headingInlineRenderer struct{ core.Renderer }

func (headingInlineRenderer) Inline(ctx *core.Ctx, spans []*paperdoc.Span, ownerID string, skip int, env core.Env) string {
	return typstinline.Inline(ctx, env, spans, ownerID, skip)
}

func headingTestSpan(text, shape, series, generic string) *paperdoc.Span {
	return &paperdoc.Span{
		Type: "text",
		Text: new(text),
		Style: &paperdoc.Style{
			Shape:   new(shape),
			Series:  new(series),
			Generic: new(generic),
			SizeSP:  new(int64(589824)),
		},
	}
}

// A heading strips class-level bold, small caps and size, drops its printed full stop, and
// keeps inline italic and monospace contrast in its title.
func TestHeadingTitleKeepsInlineContrast(t *testing.T) {
	ctx := core.New(core.DocFacts{}, headingInlineRenderer{})
	node := &paperdoc.Node{
		ID:   "h",
		Type: "heading",
		Content: []*paperdoc.Span{
			headingTestSpan("Title ", "n", "bx", "serif"),
			headingTestSpan("Emph", "it", "m", "serif"),
			headingTestSpan(" ", "n", "bx", "serif"),
			headingTestSpan("Code", "n", "m", "monospace"),
			headingTestSpan(".", "n", "bx", "serif"),
		},
	}
	info := &headingInfo{titleEnd: strtext.Size(markup.Marked(node))}
	got := headingTitle(ctx, core.Env{}, node, info)
	if want := `Title #emph[Emph] #raw("Code")`; got != want {
		t.Errorf("headingTitle = %q, want %q", got, want)
	}
	for _, forbidden := range []string{"#strong[", "#text(size:", "#smallcaps["} {
		if strings.Contains(got, forbidden) {
			t.Errorf("headingTitle kept class-level styling %q: %s", forbidden, got)
		}
	}
}

func TestHeadingTitleStripsClassSmallCaps(t *testing.T) {
	ctx := core.New(core.DocFacts{}, headingInlineRenderer{})
	node := &paperdoc.Node{
		ID:      "h",
		Type:    "heading",
		Content: []*paperdoc.Span{headingTestSpan("Caps", "sc", "bx", "serif")},
	}
	info := &headingInfo{titleEnd: strtext.Size(markup.Marked(node))}
	if got, want := headingTitle(ctx, core.Env{}, node, info), "Caps"; got != want {
		t.Errorf("headingTitle = %q, want %q", got, want)
	}
}
