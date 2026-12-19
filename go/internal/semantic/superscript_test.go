package semantic

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A citation number TeX set raised (script super: the cite package's superscript, natbib's super) is a
// superscript: <sup> in the Markdown (its leading space outside), #super[] in the Typst. A plain run is neither.
func TestRaisedCitationNumbersAreSuperscripts(t *testing.T) {
	roman := map[string]any{"series": "m", "shape": "n", "size_sp": int64(458752)}
	size := points(int64(458752))
	cases := []struct {
		span          map[string]any
		markdown, typ string
	}{
		{map[string]any{"type": "text", "text": " 3", "style": roman, "script": "super", "citation": int64(1)},
			` <sup>3</sup>`, `#super[#text(size: ` + size + `, " 3")]`},
		{map[string]any{"type": "text", "text": "–", "script": "super"}, `<sup>–</sup>`, `#super[#text("–")]`},
		{map[string]any{"type": "text", "text": "vis", "script": "sub"}, `<sub>vis</sub>`, `#sub[#text("vis")]`},
		{map[string]any{"type": "text", "text": "12", "style": roman}, "12", `#text(size: ` + size + `, "12")`},
	}
	md, ty := &markdown{}, &typst{}
	for _, c := range cases {
		span := paperdoc.SpanFromMap(c.span)
		if got := md.styledText(span); got != c.markdown {
			t.Errorf("markdown %v = %q, want %q", c.span["text"], got, c.markdown)
		}
		if got := ty.styledText(span); got != c.typ {
			t.Errorf("typst %v = %q, want %q", c.span["text"], got, c.typ)
		}
	}
}
