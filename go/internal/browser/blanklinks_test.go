package browser

import (
	"testing"

	"github.com/sarielhp/relatex/internal/extlinks"
)

// books/0003 (decision 135): "arXiv: 1701.00002 [cs.CG]" links the formula, the space after it
// and "[cs.CG]". The page writes the blank space as plain text, so the check expects no anchor
// for it; an anchor that does show it still fails, as a missing named one does.

func blankLinkDocument() map[string]any {
	linked := func(text string) map[string]any {
		return map[string]any{"type": "text", "text": text, extlinks.Field: "n-link"}
	}
	return map[string]any{
		"schema_version": "paper-0.2",
		"block_order":    []any{"n-block"},
		"nodes": map[string]any{"n-block": map[string]any{"content": []any{
			map[string]any{"type": "text", "text": "arXiv:"}, linked(" "), linked("[cs.CG]")}}},
		"external_links": map[string]any{"items": map[string]any{"n-link": map[string]any{"href": "https://arxiv.org/abs/1701.00002"}}},
	}
}

// pageLinks is the inventory's links for the document's descriptors at the given spans.
func pageLinks(document map[string]any, spans ...int64) []any {
	shown := []any{}
	for _, row := range extlinks.Descriptors("../../..", document, true) {
		for _, span := range spans {
			if equalValues(row["span"], span) {
				shown = append(shown, mergeMaps(row, map[string]any{"rel": "noopener noreferrer", "visible": true}))
			}
		}
	}
	return shown
}

func frontmatterInventory(links []any) map[string]any {
	return map[string]any{"frontmatter": map[string]any{"metadata": nil, "decorations": []any{}, "links": links}}
}

func verifyFails(inventory, document map[string]any) (failed bool) {
	defer func() { failed = recover() != nil }()
	verifyFrontmatter(readDOM(inventory), readPaper("../../..", document))
	return false
}

func TestABlankTextLinkIsNoAnchorOnThePage(t *testing.T) {
	document := blankLinkDocument()
	if verifyFails(frontmatterInventory(pageLinks(document, 2)), document) {
		t.Error("the page without an anchor for the blank link failed")
	}
	if !verifyFails(frontmatterInventory(pageLinks(document, 1, 2)), document) {
		t.Error("an anchor showing the blank link passed")
	}
	if !verifyFails(frontmatterInventory(pageLinks(document)), document) {
		t.Error("a page without the named link passed")
	}
}

func TestABlankTextLinkIsNoBrokenLink(t *testing.T) {
	document := blankLinkDocument()
	inventory := map[string]any{"unsafeNodes": int64(0), "brokenLinks": int64(1), "resources": []any{}, "images": []any{}}
	if got := safeInventory(readDOM(inventory), readPaper("../../..", document), 0).brokenLinks.raw; !equalValues(got, int64(0)) {
		t.Errorf("brokenLinks = %v, want 0 for the one anchored link", got)
	}
}

func TestTheLinksOfNoticesLeadToWhatTheyPrint(t *testing.T) {
	document := blankLinkDocument()
	inventory := func(change map[string]any) map[string]any {
		link := map[string]any{"href": "https://pos.sissa.it/", "text": "https://pos.sissa.it/", "rel": "noopener noreferrer", "visible": true}
		page := frontmatterInventory(pageLinks(document, 2))
		page["frontmatter"].(map[string]any)["notice_links"] = []any{mergeMaps(link, change)}
		return page
	}
	if verifyFails(inventory(nil), document) {
		t.Error("a notice with a link to the address it prints failed")
	}
	for _, change := range []map[string]any{{"href": "https://other.org/"}, {"rel": nil}, {"visible": false}, {"href": "javascript:x", "text": "javascript:x"}} {
		if !verifyFails(inventory(change), document) {
			t.Errorf("a notice with %v passed", change)
		}
	}
}
