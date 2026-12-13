package epub

import (
	"strings"
	"testing"
)

func TestRewriteSVGLinksPointsAtTheOwningDocument(t *testing.T) {
	documents := []contentDocument{{name: "index.xhtml"}, {name: "bib.xhtml"}}
	owner := map[string]int{"n-bib": 1}
	svg := []byte(`<svg><a href='#n-bib' style='text-decoration:none'><text>x</text></a>` +
		`<use xlink:href='#font_1'/><a href="#elsewhere">y</a></svg>`)
	got := string(rewriteSVGLinks(svg, "figs/fig-2.svg", documents, owner))
	for _, want := range []string{`href='../bib.xhtml#n-bib'`, `xlink:href='#font_1'`, `href="#elsewhere"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
}
