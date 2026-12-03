package typstsource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A heading set in several lines (decision 126) is written with Typst's line break after the
// line-break span's space: "Appendix A \ Proof".
func TestHeadingLineBreakIsATypstLineBreak(t *testing.T) {
	spans := []*paperdoc.Span{
		{Type: "text", Text: new("Appendix A")},
		{Type: "text", Text: new(" "), LineBreak: true},
		{Type: "text", Text: new("Proof")},
	}
	e := &exporter{}
	if got, want := e.inline(spans, "h", 0), `Appendix A \ Proof`; got != want {
		t.Errorf("inline = %q, want %q", got, want)
	}
}
