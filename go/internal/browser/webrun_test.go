package browser

import (
	"strings"
	"testing"
)

// The pieces of a link to the web that is printed in several are read as the links the document lists, each with the address of
// the one link around them; a run with other words in it, or with one piece, is a link the document does not know.
func TestThePiecesOfAWebLinkAreReadOneByOne(t *testing.T) {
	const run = `<p id="p" data-block="paragraph"><span data-kind="text">See </span><span data-join><a data-web-run href="https://e.org/x" rel="noopener noreferrer">` +
		`<span data-web-piece="n-1" data-kind="text">No fast</span><span data-kind="text"> </span><span data-web-piece="n-2" data-kind="text">way</span></a></span></p>`
	read := func(content string) string {
		script := `JSON.stringify((` + frontmatterScript + `).links.map(l => [l.id, l.href, l.text, l.span, l.start]))`
		return longPage(t, content, script)[0].(string)
	}
	if got := read(run); got != `[["n-1","https://e.org/x","No fast",1,0],["n-2","https://e.org/x","way",3,0]]` {
		t.Errorf("pieces of a run = %v", got)
	}
	foreign := strings.Replace(run, `data-kind="text"> </span>`, `data-kind="text"> new </span>`, 1)
	alone := strings.Replace(run, ` data-web-piece="n-2"`, "", 1)
	for _, content := range []string{foreign, alone} {
		if got := read(content); !strings.HasPrefix(got, `[[null,"https://e.org/x",`) || strings.Contains(got, "n-1") {
			t.Errorf("a run with other words = %v", got)
		}
	}
}

// A formula in the linked title of a reference is read as the link around it, its words as words.
func TestAFormulaInAWebLinkOfAReferenceIsTheLink(t *testing.T) {
	const entry = `<p id="p" data-block="paragraph"><span data-join><a data-web-run href="https://e.org/x" rel="noopener noreferrer">` +
		`<span data-web-piece="n-1" data-kind="text" data-bibliography-entry="1">The</span><span data-kind="text"> </span>` +
		`<span data-web-piece="n-2" data-kind="math" data-bibliography-entry="1"><math><mi>k</mi></math></span></a></span></p>`
	got := longPage(t, entry, `JSON.stringify((`+citationsScript+`).map(c => [c.index, c.tag, c.href, c.continues]))`)[0].(string)
	if want := `[[0,"span",null,false],[2,"a","https://e.org/x",false]]`; got != want {
		t.Errorf("the pieces of a linked title = %s, want %s", got, want)
	}
}
