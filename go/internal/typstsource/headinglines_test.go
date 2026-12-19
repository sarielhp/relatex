package typstsource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/typstinline"
)

// A heading set in several lines (decision 126) is written with Typst's line break after the
// line-break span's space: "Appendix A \ Proof".
func TestHeadingLineBreakIsATypstLineBreak(t *testing.T) {
	spans := []*paperdoc.Span{
		{Type: "text", Text: new("Appendix A")},
		{Type: "text", Text: new(" "), LineBreak: true},
		{Type: "text", Text: new("Proof")},
	}
	e := hosted(core.DocFacts{}, &testWriter{})
	if got, want := typstinline.Inline(e.ctx, core.Env{}, spans, "h", 0), `Appendix A \ Proof`; got != want {
		t.Errorf("inline = %q, want %q", got, want)
	}
}
