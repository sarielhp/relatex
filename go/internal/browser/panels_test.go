package browser

import (
	"strings"
	"testing"
)

// The boxes of the page are those of the document: the same blocks on the same ground, in the same frame.
func TestPanelsAreThoseOfTheDocument(t *testing.T) {
	inventory := strings.TrimSuffix(strings.TrimSpace(script(repositoryRoot(t), "browser_inventory.js")), ";")
	probe := `(() => { try { return JSON.stringify(` + inventory + `); } catch (error) { return error.message; } })()`
	title := map[string]any{"number": int64(1), "fill": "#800000", "line": "#0000ff", "line_pt": 1.0, "title": true}
	body := map[string]any{"number": int64(1), "fill": "#cccccc", "line": "#0000ff", "line_pt": 1.0}
	nodes := map[string]any{
		"d": map[string]any{"type": "document", "children": []any{"a", "b", "c"}},
		"a": map[string]any{"type": "paragraph", "panel": title}, "b": map[string]any{"type": "paragraph", "panel": body}, "c": map[string]any{"type": "paragraph"},
	}
	paragraph := func(id, mark string) string {
		return `<p id="` + id + `" data-block="paragraph" ` + mark + `><span data-kind="text">words</span></p>`
	}
	box := func(style, content string) string {
		return `<div class="panel" style="` + style + `">` + content + `</div>`
	}
	const whole, titled, numbers = "background:#cccccc;border:1pt solid #0000ff", `data-panel-title style="background:#800000"`, "The page differs in the number of boxes around blocks"
	const differs = "The page differs in the box around [a b]"
	inside, after := paragraph("a", titled)+paragraph("b", ""), paragraph("c", "")
	for name, test := range map[string]struct{ page, want string }{
		"as recorded":             {box(whole, inside) + after, ""},
		"no box":                  {inside + after, numbers},
		"a box too many":          {box(whole, inside) + box(whole, after), numbers},
		"without its ground":      {box("border:1pt solid #0000ff", inside) + after, differs},
		"without its frame":       {box("background:#cccccc", inside) + after, differs},
		"a frame of another ink":  {box("background:#cccccc;border:1pt solid #000000", inside) + after, differs},
		"with its sides alone":    {box(whole+";border-block:0", inside) + after, differs},
		"a title that is none":    {box(whole, paragraph("a", "")+paragraph("b", "")) + after, differs},
		"a title of other ground": {box(whole, paragraph("a", "data-panel-title")+paragraph("b", "")) + after, differs},
		"another block in it":     {box(whole, inside+after), differs},
		"a block out of it":       {box(whole, paragraph("a", titled)+paragraph("b", `style="width:3000px"`)) + after, "A block stands out of its box: b"},
	} {
		got := longPage(t, test.page, probe)[0].(string)
		if strings.HasPrefix(got, "{") {
			text := got
			got = failure(func() { verifyPanels(readDOM(decoded(t, text).Plain()), nodes) })
		}
		if got != test.want {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}
}
