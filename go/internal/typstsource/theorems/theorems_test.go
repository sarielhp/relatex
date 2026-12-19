package theorems

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/typstinline"
)

type theoremInlineRenderer struct{ core.Renderer }

func (theoremInlineRenderer) Inline(ctx *core.Ctx, spans []*paperdoc.Span, ownerID string, skip int, env core.Env) string {
	return typstinline.Inline(ctx, env, spans, ownerID, skip)
}

func (theoremInlineRenderer) Render(*core.Ctx, string, core.Env) string { return "" }

func theoremSpan(text, shape string) *paperdoc.Span {
	return &paperdoc.Span{
		Type: "text",
		Text: new(text),
		Style: &paperdoc.Style{
			Shape:  new(shape),
			Series: new("m"),
		},
	}
}

func renderTheoremForTest(t *testing.T, title string, headShape string, body []*paperdoc.Span) string {
	t.Helper()
	content := []*paperdoc.Span{theoremSpan(title+" 1. ", headShape)}
	content = append(content, body...)
	paragraph := &paperdoc.Node{ID: "p", Type: "paragraph", Content: content}
	node := &paperdoc.Node{
		ID:       "t",
		Type:     "theorem",
		Children: []string{"p"},
		Semantics: &paperdoc.Semantics{
			Title:       new(title),
			Environment: new("theorem"),
			Counter:     new("theorem"),
		},
	}
	ctx := core.New(core.DocFacts{Nodes: map[string]*paperdoc.Node{"t": node, "p": paragraph}}, theoremInlineRenderer{})
	Install(ctx)
	theoremsOf(ctx).BeginPass(ctx)
	return Theorem(ctx, core.Env{}, node)
}

// A recorded italic theorem body stays italic, and an upright recorded run inside it keeps
// its upright contrast without nested #emph[#emph[...]].
func TestTheoremKeepsRecordedItalicBodyAndUprightContrast(t *testing.T) {
	out := renderTheoremForTest(t, "Theorem", "n", []*paperdoc.Span{
		theoremSpan("Alpha ", "it"),
		theoremSpan("upright", "n"),
		theoremSpan(" Omega", "it"),
	})
	if !strings.Contains(out, `body-style: it => it`) {
		t.Errorf("theorem definition does not use identity body style:\n%s", out)
	}
	if !strings.Contains(out, `#emph[Alpha] upright#emph[ Omega]`) && !strings.Contains(out, `#emph[Alpha] upright #emph[Omega]`) {
		t.Errorf("theorem body lost recorded italic/upright contrast:\n%s", out)
	}
	if strings.Contains(out, "#emph[#emph") {
		t.Errorf("theorem body has nested #emph:\n%s", out)
	}
}

// An italic head span does not make the theorem body italic when the records mark it upright.
func TestTheoremUprightBodyStaysUpright(t *testing.T) {
	out := renderTheoremForTest(t, "Remark", "it", []*paperdoc.Span{
		theoremSpan("Body stays upright.", "n"),
	})
	if !strings.Contains(out, `body-style: it => it`) {
		t.Errorf("theorem definition does not use identity body style:\n%s", out)
	}
	if strings.Contains(out, "#emph[") {
		t.Errorf("upright theorem body was wrapped in #emph:\n%s", out)
	}
	if !strings.Contains(out, "Body stays upright.") {
		t.Errorf("theorem body missing:\n%s", out)
	}
}
