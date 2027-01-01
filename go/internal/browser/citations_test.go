package browser

import (
	"strings"
	"testing"
)

// A citation link anchor names itself cite-<link> (the target of the entry's back links). The page
// inventory validates those anchors but leaves them out of the document ids, and leaves each
// bibliography entry's back-link run out of the block's spans; malformed or duplicated anchors and
// runs stay refused, and the Go comparison on the page's inventory refuses bad back links.
func TestCitationInventoryValidatesAnchorsAndBacklinkRuns(t *testing.T) {
	const block = `<p id="p" data-block="paragraph"><span data-kind="text">First </span>` +
		`<a data-citation-link="7" id="cite-7" href="#e1" data-kind="text">1</a></p>`
	const entry = `<p id="e1" data-block="paragraph"><span data-kind="text">[1] A. Author</span>` +
		`<span data-citation-backlinks><a data-citation-backref role="doc-backlink" href="#cite-7" aria-label="Back to citation">↩</a></span></p>`
	inventory := strings.TrimSuffix(strings.TrimSpace(script(repositoryRoot(t), "browser_inventory.js")), ";")
	probe := func(change string) string {
		return `(() => {
			` + change + `
			try {
				const page = ` + inventory + `;
				return JSON.stringify({blocks: page.blocks.map(b => [b.id, b.content.map(c => c.text)]), ids: page.ids});
			} catch (error) { return error.message; }
		})()`
	}
	pageProbe := func(change string) string {
		return `(() => {
			` + change + `
			try {
				const page = ` + inventory + `;
				return JSON.stringify(page);
			} catch (error) { return error.message; }
		})()`
	}
	check := func(content, change string) string {
		text := longPage(t, content, pageProbe(change))[0].(string)
		if !strings.HasPrefix(text, "{") {
			return text
		}
		return failure(func() { verifyCitationBacklinks(readDOM(decoded(t, text).Plain())) })
	}
	valid := longPage(t, block+entry, probe(""))[0]
	if valid != `{"blocks":[["p",["First ","1"]],["e1",["[1] A. Author"]]],"ids":["p","e1"]}` {
		t.Errorf("valid page inventory = %s", valid)
	}
	copied := longPage(t, block+`<p id="c" data-block="paragraph"><a data-citation-link="8" data-citation-copy href="#e1" data-kind="text">2</a></p>`+entry, probe(""))[0]
	if copied != `{"blocks":[["p",["First ","1"]],["c",["2"]],["e1",["[1] A. Author"]]],"ids":["p","c","e1"]}` {
		t.Errorf("citation copy page inventory = %s", copied)
	}
	// Outside main (a preview card, or a template's copies) a citation link needs neither.
	outside := `const link = document.querySelector('a[data-citation-link]').cloneNode(true); link.removeAttribute('id');
		const template = document.createElement('template'); template.content.append(link.cloneNode(true));
		document.body.append(link, template);`
	if got := longPage(t, block+entry, probe(outside))[0]; got != valid {
		t.Errorf("citation links outside main: %v", got)
	}
	later := block + `<p id="q" data-block="paragraph"><a data-citation-link="7" data-citation-cont href="#e1" data-kind="text">+</a></p>`
	if got := longPage(t, later+entry, probe(""))[0]; got != `{"blocks":[["p",["First ","1"]],["q",["+"]],["e1",["[1] A. Author"]]],"ids":["p","q","e1"]}` {
		t.Errorf("a later piece in the next paragraph: %v", got)
	}
	const unmarked = "Citation link needs exactly one of an anchor id, the continuation mark and the copy mark"
	// The later pieces of a link carry the continuation mark, anywhere after its anchor.
	pieces := strings.Replace(block, `data-kind="text">1</a>`, `data-kind="text">1</a><span data-line-break data-kind="text"> <br></span><span data-join><a data-citation-link="7" data-citation-cont href="#e1" data-kind="text">+</a></span>`, 1)
	if got := longPage(t, pieces+entry, probe(""))[0]; got != `{"blocks":[["p",["First ","1"," ","+"]],["e1",["[1] A. Author"]]],"ids":["p","e1"]}` {
		t.Errorf("citation pieces page inventory = %v", got)
	}
	// The pieces of one run are spans inside one link, and read back as the block's spans.
	run := strings.Replace(block, `<a data-citation-link="7" id="cite-7" href="#e1" data-kind="text">1</a>`,
		`<span data-join><a data-citation-run data-citation-link="7" id="cite-7" href="#e1"><span data-kind="text">1</span><span data-kind="text">+</span></a></span>`, 1)
	if got := longPage(t, run+entry, probe(""))[0]; got != `{"blocks":[["p",["First ","1","+"]],["e1",["[1] A. Author"]]],"ids":["p","e1"]}` {
		t.Errorf("citation run page inventory = %v", got)
	}
	const adjacent, badRun = "Citation link written as adjacent links", "Invalid citation link run"
	second := `<a data-citation-link="7" data-citation-cont href="#e1" data-kind="text">+</a>`
	split := []struct{ content, change, want string }{
		{strings.Replace(block, `>1</a>`, `>1</a>`+second, 1) + entry, ``, adjacent},
		{strings.Replace(block, `>1</a>`, `>1</a><span data-join>`+second+`</span>`, 1) + entry, ``, adjacent},
		{run + entry, `document.querySelector('[data-citation-run] > span').setAttribute('data-citation-link', '7');`, badRun},
		{run + entry, `document.querySelector('[data-citation-run] > span').remove();`, badRun},
		{run + entry, `document.querySelector('[data-citation-run] > span').setAttribute('tabindex', '0');`, badRun},
		{run + entry, `document.querySelector('[data-citation-run]').closest('[data-join]').after(document.querySelector('[data-citation-run]').cloneNode(true));
			const copy = document.querySelectorAll('[data-citation-run]')[1]; copy.removeAttribute('id'); copy.dataset.citationCont = '';`, adjacent},
	}
	const unnamed = "Focusable citation link without an accessible name"
	hide := `document.querySelectorAll('[data-citation-run] > span').forEach(c => c.setAttribute('aria-hidden', 'true'));`
	leave := `const link = document.querySelector('[data-citation-run]'); link.tabIndex = -1; link.setAttribute('aria-hidden', 'true');`
	split = append(split, []struct{ content, change, want string }{
		{run + entry, hide, unnamed},
		{run + entry, hide + `document.querySelector('[data-citation-run]').setAttribute('aria-label', '1+');`, unnamed},
		{block + entry, `document.querySelector('a[data-citation-link]').textContent = '';`, unnamed},
	}...)
	if got := longPage(t, run+entry, probe(hide+leave))[0].(string); !strings.HasPrefix(got, "{") {
		t.Errorf("a hidden run out of the Tab order = %v", got)
	}
	// The pieces of one reference's run read back as spans, each with the run's target.
	reference := run + `<p id="r" data-block="paragraph"><a data-reference-run data-label="e" aria-label="NLS a" href="#e1">` +
		`<span data-kind="reference" data-label="e">NLS</span><span data-kind="reference" data-label="e">a</span></a></p>`
	if got := longPage(t, reference+entry, probe(""))[0].(string); !strings.Contains(got, `["r",["NLS","a"]]`) {
		t.Errorf("reference run page inventory = %v", got)
	}
	const badReference = "Invalid reference link run"
	split = append(split, []struct{ content, change, want string }{
		{reference + entry, `document.querySelector('[data-reference-run] > span').dataset.label = 'f';`, badReference},
		{reference + entry, `document.querySelector('[data-reference-run] > span').remove();`, badReference},
		{reference + entry, `document.querySelector('[data-reference-run]').removeAttribute('aria-label');`, badReference},
	}...)
	for _, test := range split {
		if got := check(test.content, test.change); got != test.want {
			t.Errorf("split citation link accepted: %v, want %q", got, test.want)
		}
	}
	const astray = "Citation link continuation without its anchor before it"
	// A repeated copy (a longtable head's) has its link's target and name.
	const differs = "Citation link copy differs from its link"
	repeated := block + `<p id="c" data-block="paragraph"><a data-citation-link="7" data-citation-copy href="#e1" data-kind="text">1</a></p>`
	if got := check(repeated+entry, ``); got != "" {
		t.Errorf("a faithful citation copy: %v", got)
	}
	invalid := []struct {
		content string
		change  string
		want    string
	}{
		{block + entry, `document.querySelector('a[data-citation-link]').removeAttribute('id');`, unmarked},
		{block + entry, `document.querySelector('a[data-citation-link]').setAttribute('data-citation-copy', '');`, unmarked},
		{pieces + entry, `document.querySelector('a[data-citation-cont]').dataset.citationLink = '8';`, astray},
		{pieces + entry, `document.querySelector('a[data-citation-cont]').removeAttribute('data-citation-cont');`, unmarked},
		{pieces + entry, `document.getElementById('p').prepend(document.querySelector('a[data-citation-cont]'));`, astray},
		{`<p id="q" data-block="paragraph"><a data-citation-link="7" data-citation-cont href="#e1">+</a></p>` + block + entry, ``, astray},
		{repeated + entry, `document.querySelector('a[data-citation-copy]').setAttribute('href', '#p');`, differs},
		{repeated + entry, `document.querySelector('a[data-citation-copy]').setAttribute('aria-label', 'Reference 2: B. Other');`, differs},
		{block + entry + `<p id="p">again</p>`, ``, "Duplicated id on the page: p"},
		{block + entry, `document.querySelector('a[data-citation-link]').id = 'cite-8';`, "Invalid or duplicated citation link anchor"},
		{block + `<a data-citation-link="7" id="cite-7" href="#e1">2</a>` + entry, ``, "Invalid or duplicated citation link anchor"},
		{block + entry, `document.querySelector('a[data-citation-backref]').removeAttribute('aria-label');`, "Invalid citation back-link run"},
		{block + entry, `document.querySelector('a[data-citation-backref]').setAttribute('href', '#cite-99');`, "Invalid citation back links"},
		{block + entry, `document.querySelector('[data-citation-backlinks]').remove();`, "Invalid citation back links"},
		{block + entry, `document.querySelector('[data-citation-backlinks]').append(document.querySelector('a[data-citation-backref]').cloneNode(true));`, "Invalid citation back links"},
	}
	for _, test := range invalid {
		if got := check(test.content, test.change); got != test.want {
			t.Errorf("invalid citation markup accepted: %v, want %q", got, test.want)
		}
	}
}

// A reference of a bibliography entry to a formula's row links to the display holding it: the
// citations read the row it names, and any other link's href as written.
func TestCitationInventoryReadsTheRowALinkNames(t *testing.T) {
	const entry = `<p id="e1" data-block="paragraph">` +
		`<a data-kind="reference" href="#d1" data-row-target="r1" data-bibliography-entry="1">10</a>` +
		`<a data-kind="reference" href="#t2" data-bibliography-entry="1">2</a></p>`
	rows := asListVal(longPage(t, entry, citationsScript)[0])
	if len(rows) != 2 || asMap(rows[0])["href"] != "#r1" || asMap(rows[1])["href"] != "#t2" {
		t.Errorf("citation links = %v", rows)
	}
}

// A tag such as NLS$_a$ is text and a formula: one link of a bibliography entry, whose pieces all read its target.
func TestCitationInventoryReadsTheOneLinkOfAReferenceRun(t *testing.T) {
	const lead = `<span data-kind="text" data-bibliography-entry="1">By</span>`
	const number = `<span data-kind="reference" data-label="e" data-bibliography-entry="1">NLS</span>`
	const space = `<span data-kind="text" data-bibliography-entry="1"> </span>`
	const formula = `<span data-reference-label="e" data-kind="math" data-bibliography-entry="1">a</span>`
	const run = `<a data-reference-run data-label="e" aria-label="Equation NLS_a" `
	span := func(fields map[string]any) any {
		fields["bibliography_entry"] = int64(1)
		return fields
	}
	paper := readPaper("", map[string]any{"block_order": []any{"b"}, "frontmatter": map[string]any{}, "nodes": map[string]any{"b": map[string]any{"content": []any{
		span(map[string]any{"type": "text", "text": "By"}),
		span(map[string]any{"type": "reference", "text": "NLS", "label": "e", "target": "n-e", "use": int64(1)}),
		span(map[string]any{"type": "text", "text": " "}),
		span(map[string]any{"type": "math", "node": "m", "link_label": "e", "link_target": "n-e", "use": int64(1)}),
	}}}})
	refused := func(body string) (failed bool) {
		rows := longPage(t, `<p id="b" data-block="paragraph">`+lead+body+`</p>`, citationsScript)[0]
		defer func() { failed = recover() != nil }()
		verifyCitations(&domSnapshot{citations: field{"citations", rows, true}}, paper)
		return false
	}
	for body, wrong := range map[string]bool{
		run + `href="#n-e">` + number + space + formula + `</a>`:                                                    false,
		run + `href="#d" data-row-target="n-e">` + number + space + formula + `</a>`:                                false,
		run + `href="#n-f">` + number + space + formula + `</a>`:                                                    true,
		run + `href="#n-e">` + number + `</a>` + space + run + `href="#n-e">` + formula + `</a>`:                    true,
		`<a data-kind="reference" data-label="e" href="#n-e" data-bibliography-entry="1">NLS</a>` + space + formula: true,
		number + space + formula: true,
	} {
		if got := refused(body); got != wrong {
			t.Errorf("refused = %v for %s", got, body)
		}
	}
}
