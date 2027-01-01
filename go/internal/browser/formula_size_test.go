package browser

import (
	"strings"
	"testing"
)

// A formula in a sentence or a cell is as large as the text beside it (papers4/1144: a ± of full size beside digits of 7 pt).
func TestAFormulaIsAsLargeAsTheTextBesideIt(t *testing.T) {
	const page = `<p id="e" data-block="paragraph"><span data-kind="text" data-text-style="{}" style="font-size:.7rem">1.1146</span>` +
		`<span id="m" data-kind="math" style="font-size:.7rem"><math><mo>±</mo></math></span></p>` +
		`<p class="program"><span data-program-number="" data-kind="text" data-text-style="{}" style="font-size:.8rem">5:</span>` +
		`<span data-kind="math"><math><mi>S</mi></math></span></p>`
	inventory := strings.TrimSuffix(strings.TrimSpace(script(repositoryRoot(t), "browser_inventory.js")), ";")
	read := func(change string) string {
		return longPage(t, page, `(() => { `+change+` try { `+inventory+`; return ''; } catch (error) { return error.message; } })()`)[0].(string)
	}
	const filled = `const m = document.getElementById('m'), gap = m.cloneNode(false), n = m.previousElementSibling.cloneNode(true);
		gap.removeAttribute('id'); gap.dataset.kind = 'text'; gap.textContent = '  '; n.style.fontSize = '1rem'; m.after(gap, n);`
	if got := read(filled); got != "" {
		t.Errorf("a page number at the other edge of the line: %s", got)
	}
	if got := read(filled + ` gap.textContent = ' ';`); !strings.HasPrefix(got, "A formula of 11.2 px beside text of 16") {
		t.Errorf("larger words behind a space: %q", got)
	}
	if got := read(""); got != "" {
		t.Errorf("a formula of the text's size: %s", got)
	}
	if got := read(`document.getElementById('m').style.fontSize = '';`); !strings.HasPrefix(got, "A formula of 16 px beside text of 11.2") {
		t.Errorf("a formula of full size: %q", got)
	}
	// A space of the subscript's font behind the formula has no letters (papers/0069); a formula of its size is refused.
	const space = `const m = document.getElementById('m'), t = m.previousElementSibling, s = t.cloneNode(true), w = t.cloneNode(true);` +
		` s.textContent = ' '; s.style.fontSize = '.5rem'; m.after(s, w); t.remove();`
	if got := read(space); got != "" {
		t.Errorf("a formula before a small space: %s", got)
	}
	if got := read(space + ` m.style.fontSize = '.5rem';`); !strings.HasPrefix(got, "A formula of 8 px beside text of 11.2") {
		t.Errorf("a formula of the size of a space: %q", got)
	}
	const small = `const m = document.getElementById('m'); m.dataset.textSize = 'smaller'; m.style.fontSize = '.5rem';`
	if got := read(small + ` const w = m.previousElementSibling.cloneNode(true); w.style.fontSize = '.5rem'; m.after(w);`); got != "" {
		t.Errorf("a formula of the smaller size, marked so: %s", got)
	}
	if got := read(small + ` const w = m.previousElementSibling.cloneNode(true); m.after(w);`); !strings.HasPrefix(got, "A formula of 8 px beside text of 11.2") {
		t.Errorf("a marked formula smaller than both: %q", got)
	}
	if got := read(small); got != "A smaller formula has text on one side only" {
		t.Errorf("a marked formula with text on one side: %q", got)
	}
}
