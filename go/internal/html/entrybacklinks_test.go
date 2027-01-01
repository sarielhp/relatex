// suite: unit
package html

import (
	"strings"
	"testing"
)

// The link back to the citation stands behind the whole entry, its address in a paragraph of its own included.
func TestBacklinksStandBehindTheWholeEntry(t *testing.T) {
	p := listPaper("heading", "*[1] A. Author.", "+https://a.example/one", "*[2] B. Author.")
	p.doc.Citations = map[string]any{
		"links":   []any{map[string]any{"id": int64(11), "entry": int64(1)}, map[string]any{"id": int64(12), "entry": int64(2)}},
		"entries": []any{map[string]any{"id": int64(1), "key": "a", "blocks": []any{"b", "c"}}, map[string]any{"id": int64(2), "key": "b", "blocks": []any{"d"}}}}
	page := p.fillCitationBacklinks(p.RenderNode("root") + `<a data-citation-link="11" id="cite-11">1</a><a data-citation-link="12" id="cite-12">2</a>`)
	for id, want := range map[string]string{"b": "", "c": `href="#cite-11"`, "d": `href="#cite-12"`} {
		_, paragraph, _ := strings.Cut(page, `<p id="`+id+`"`)
		paragraph, _, _ = strings.Cut(paragraph, "</p>")
		if strings.Contains(paragraph, "data-citation-backlinks") != (want != "") || !strings.Contains(paragraph, want) {
			t.Errorf("paragraph %s: %s", id, paragraph)
		}
	}
}
