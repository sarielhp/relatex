package browser

import (
	"strings"
	"testing"
)

// A paragraph the document has right behind another stands so on the page, without room between them, and no other does.
func TestCloseParagraphsAreThoseOfTheDocument(t *testing.T) {
	inventory := strings.TrimSuffix(strings.TrimSpace(script(repositoryRoot(t), "browser_inventory.js")), ";")
	probe := `(() => { try { return JSON.stringify(` + inventory + `); } catch (error) { return error.message; } })()`
	nodes := map[string]any{"a": map[string]any{"type": "paragraph"}, "b": map[string]any{"type": "paragraph", "close": true}}
	paragraph := func(id, mark string) string {
		return `<p id="` + id + `" data-block="paragraph" style="margin:1rem 0` + mark + `><span data-kind="text">words</span></p>`
	}
	const near, apart, plain = `;margin-top:-1rem" data-close`, `" data-close`, `"`
	for name, test := range map[string]struct{ page, want string }{
		"right behind the other":     {paragraph("a", plain) + paragraph("b", near), ""},
		"with room between them":     {paragraph("a", plain) + paragraph("b", apart), "A close paragraph 16 px below the one before it"},
		"without its mark":           {paragraph("a", plain) + paragraph("b", plain), "The page differs in the paragraphs right behind another"},
		"behind no paragraph":        {paragraph("b", near) + paragraph("a", plain), "A close paragraph behind no paragraph"},
		"another one marked with it": {paragraph("c", plain) + paragraph("a", near) + paragraph("b", near), "The page differs in the paragraphs right behind another"},
	} {
		got := longPage(t, test.page, probe)[0].(string)
		if strings.HasPrefix(got, "{") {
			text := got
			got = failure(func() { verifyCloseLines(readDOM(decoded(t, text).Plain()), nodes) })
		}
		if got != test.want {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}
}
