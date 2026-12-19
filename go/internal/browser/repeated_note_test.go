package browser

import (
	"strings"
	"testing"
)

// A repeated cell still has to match the first print, including its note
// destination, and the first print must own the sole return anchor.
func TestRepeatedNoteInventory(t *testing.T) {
	const mark = ` data-kind="note_reference" role="doc-noteref" href="#n1">1</a></div></td></tr>`
	content := `<div id="p" data-block="paragraph"><table id="t" data-schema="table-2" data-kind="table_grid" data-grid-meta="{}">` +
		`<tr data-occurrence="0"><td data-cell-meta='{"id":"cell"}'><div data-cell-content><a id="c1"` + mark +
		`<tr data-occurrence="1"><td data-cell-meta='{"id":"cell"}'><div data-cell-content><a data-repeat-of="c1"` + mark +
		`</table></div><aside id="n1"><a href="#c1">Back</a></aside>`
	inventory := strings.TrimSuffix(strings.TrimSpace(script(repositoryRoot(t), "browser_inventory.js")), ";")
	probe := func(change string) string {
		return `(() => {
			const row = document.querySelector('tr[data-occurrence="1"]'), copy = row.querySelector('a');
			` + change + `
			try {
				const page = ` + inventory + `;
				return [page.blocks[0].content[0].grid.cells[0].content[0].callsite, page.brokenLinks];
			} catch (error) { return error.message; }
		})()`
	}
	results := longPage(t, content, probe(""), probe(`copy.href = "#other";`),
		probe(`copy.href = "#n1"; copy.dataset.repeatOf = "other";`),
		probe(`copy.dataset.repeatOf = "c1"; row.dataset.occurrence = "0";`))
	if !equalValues(results[0], []any{"c1", int64(0)}) {
		t.Fatalf("note reference or backlink lost: %v", results)
	}
	for _, invalid := range results[1:] {
		if invalid != "Repeated rich cell changed content or geometry" {
			t.Errorf("invalid repeated reference accepted: %v", invalid)
		}
	}
}

func TestRepeatedImageInventory(t *testing.T) {
	const image = ` data-kind="image" data-asset="a" data-width-sp="10" data-height-sp="10" alt="Disk" aria-details="pic-details" aria-describedby="pic-description"></div></td></tr>`
	content := `<div id="p" data-block="paragraph"><table id="t" data-schema="table-2" data-kind="table_grid" data-grid-meta="{}">` +
		`<tr data-occurrence="0"><td data-cell-meta='{"id":"cell"}'><div data-cell-content><img id="pic"` + image +
		`<tr data-occurrence="1"><td data-cell-meta='{"id":"cell"}'><div data-cell-content><img id="pic-print-2"` + image +
		`</table></div><details data-kind="long-description" id="pic-details"><summary id="pic-summary" aria-labelledby="pic-summary pic">Description of the figure</summary>` +
		`<p id="pic-description">A circle.</p></details>`
	inventory := strings.TrimSuffix(strings.TrimSpace(script(repositoryRoot(t), "browser_inventory.js")), ";")
	probe := func(change string) string {
		return `(() => {
			const row = document.querySelector('tr:last-child'), copy = row.querySelector('img');
			` + change + `
			try {
				const page = ` + inventory + `;
				return page.blocks[0].content[0].grid.cells[0].content[0].id;
			} catch (error) { return error.message; }
		})()`
	}
	results := longPage(t, content, probe(""), probe(`copy.alt = "Changed";`),
		probe(`copy.alt = "Disk"; copy.id="other-print-2";`),
		probe(`copy.id="pic-print-2"; row.dataset.occurrence="0";`),
		probe(`row.dataset.occurrence="1"; copy.setAttribute("aria-details","missing");`))
	if results[0] != "pic" {
		t.Errorf("shared description lost: %v", results)
	}
	for _, invalid := range results[1:] {
		if invalid != "Repeated rich cell changed content or geometry" {
			t.Errorf("invalid repeated image accepted: %v", invalid)
		}
	}
}
