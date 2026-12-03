package browser

import "testing"

// A listing split by a float (html code.go, code-split) puts its lines in unnamed <pre> runs around
// the float: the inventory reads the structure's children through them, the lines and the float in
// their order, as the document has them (papers6/1386: "Browser changed paper structures").
func TestSplitListingChildrenAreItsLinesAndFloat(t *testing.T) {
	line := func(id, text string) string {
		return `<code id="` + id + `" data-block="paragraph" class="code-line">` + text + `</code>`
	}
	content := `<div id="n-c" data-structure="code" class="code-split"><pre class="code">` + line("n-l1", "a") + "\n" +
		line("n-l2", "b") + `</pre><div id="n-f" data-block="paragraph" class="paragraph">float</div><pre class="code">` +
		line("n-l3", "c") + `</pre></div>`
	results := longPage(t, content, script(repositoryRoot(t), "browser_inventory.js"))
	for _, value := range asListVal(asMap(results[0])["structures"]) {
		structure := asMap(value)
		if structure["id"] != "n-c" {
			continue
		}
		if want := []any{"n-l1", "n-l2", "n-f", "n-l3"}; !equalValues(structure["children"], want) {
			t.Fatalf("children %v, want %v", structure["children"], want)
		}
		return
	}
	t.Fatal("no code structure in the inventory")
}
