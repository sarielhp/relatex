package html

import (
	"regexp"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A citation link carries its anchor id, derived from its citation-link row; a repeated
// table-row copy keeps the original anchor's id only.
func TestCitationLinkAnchorIDs(t *testing.T) {
	p := citationPaper("entry")
	span := testSpan(map[string]any{"type": "text", "text": "1", "citation": int64(1), "citation_link": int64(3)})
	inBlocks(p, []*paperdoc.Span{span})
	got := p.citationSpan(`<span data-kind="text">1</span>`, span)
	if !strings.Contains(got, `id="cite-3"`) || !strings.Contains(got, `data-citation-link="3"`) {
		t.Errorf("citation link id: %s", got)
	}
	if strings.Contains(got, `data-citation-co`) {
		t.Errorf("citing link marked as a copy or a later piece: %s", got)
	}
	p.repeatCopy = true
	if again := p.citationSpan(`<span data-kind="text">1</span>`, span); strings.Contains(again, `id="cite-3"`) || !strings.Contains(again, ` data-citation-copy `) {
		t.Errorf("repeated citation link kept a duplicate id or lacks the copy mark: %s", again)
	}
}

// A citation printed again in a table-of-contents copy is not a citing place: it gets no
// duplicate anchor id and no back link, so only the heading and body citations reach entry a.
func TestRepeatedCitationCopiesHaveNoAnchorOrBacklink(t *testing.T) {
	text := func(value string) map[string]any { return map[string]any{"type": "text", "text": value} }
	citation := func(link int64) map[string]any {
		return map[string]any{"type": "text", "text": "1", "citation": int64(1), "citation_link": link}
	}
	nodes := map[string]any{
		"root": map[string]any{"id": "root", "type": "document", "children": []any{"ct", "copy", "h", "body", "refs", "e"}},
		"ct":   map[string]any{"id": "ct", "type": "heading", "content": []any{text("Contents")}, "semantics": map[string]any{"counter": "section"}},
		"copy": map[string]any{"id": "copy", "type": "paragraph", "content": []any{text("1 X ["), citation(1), text("] 1")}},
		"h":    map[string]any{"id": "h", "type": "heading", "content": []any{text("1 X ["), citation(2), text("]")}, "semantics": map[string]any{"counter": "section"}},
		"body": map[string]any{"id": "body", "type": "paragraph", "content": []any{text("Text ["), citation(3), text("] more.")}},
		"refs": map[string]any{"id": "refs", "type": "heading", "content": []any{text("References")}, "semantics": map[string]any{"counter": "section"}},
		"e":    map[string]any{"id": "e", "type": "paragraph", "content": []any{text("[1] A. Author")}},
	}
	document := map[string]any{
		"root": "root", "nodes": nodes,
		"main_block_order": []any{"ct", "copy", "h", "body", "refs", "e"},
		"block_order":      []any{"ct", "copy", "h", "body", "refs", "e"},
		"citations": map[string]any{
			"calls": []any{map[string]any{"id": int64(1), "keys": []any{"a"}, "targets": []any{int64(1)}}},
			"links": []any{
				map[string]any{"id": int64(1), "entry": int64(1)},
				map[string]any{"id": int64(2), "entry": int64(1)},
				map[string]any{"id": int64(3), "entry": int64(1)},
			},
			"entries": []any{map[string]any{"id": int64(1), "key": "a", "blocks": []any{"e"}}},
		},
	}
	paper := testPaper(document, nodes)
	page := paper.fillCitationBacklinks(paper.RenderNode("root"))
	if strings.Contains(page, `id="cite-1"`) || strings.Count(page, `id="cite-`) != 2 {
		t.Errorf("repeated copy kept an anchor id:\n%s", page)
	}
	// Only the contents copy's link (link 1) carries the copy mark.
	copyMark := regexp.MustCompile(`<a [^>]*data-citation-link="1"[^>]* data-citation-copy `)
	if strings.Count(page, `data-citation-copy`) != 1 || !copyMark.MatchString(page) {
		t.Errorf("want the copy mark on link 1 alone:\n%s", page)
	}
	if strings.Count(page, `data-citation-backref`) != 2 ||
		!strings.Contains(page, `href="#cite-2"`) || !strings.Contains(page, `href="#cite-3"`) ||
		strings.Contains(page, `href="#cite-1"`) {
		t.Errorf("entry a should have exactly the two citing places' back links:\n%s", page)
	}
	seen := map[string]bool{}
	for _, part := range strings.Split(page, `id="`)[1:] {
		id := strings.SplitN(part, `"`, 2)[0]
		if seen[id] {
			t.Errorf("duplicate id %q in\n%s", id, page)
		}
		seen[id] = true
	}
}

// anchors are citing places as the page holds them, in the given order.
func anchors(links ...string) string {
	var page strings.Builder
	for _, link := range links {
		page.WriteString(`<a href="#x" id="cite-` + link + `" data-kind="text">1</a>`)
	}
	return page.String()
}

// Back links reach only a paragraph entry block: bibliography entries are paragraphs, and the
// writer appends an entry's run at the end of its first block only there.
func TestCitationBacklinksOnlyOnParagraphBlocks(t *testing.T) {
	p := landmarkPaper()
	p.doc.Citations = map[string]any{
		"links": []any{
			map[string]any{"id": int64(11), "entry": int64(1)},
			map[string]any{"id": int64(12), "entry": int64(2)},
		},
		"entries": []any{
			map[string]any{"id": int64(1), "key": "a", "blocks": []any{"h2"}},
			map[string]any{"id": int64(2), "key": "b", "blocks": []any{"e1"}},
		},
	}
	if got := p.fillCitationBacklinks(p.RenderNode("h2") + anchors("11")); strings.Contains(got, "citation-backlinks") {
		t.Errorf("a non-paragraph entry block gained back links: %s", got)
	}
	if got := p.fillCitationBacklinks(p.RenderNode("e1") + anchors("12")); !strings.Contains(got, `href="#cite-12"`) {
		t.Errorf("paragraph entry block lacks its back link: %s", got)
	}
}

// Each cited bibliography entry ends with its back links in the order of the citing anchors on
// the page (a note's follow the main text, whatever the citation graph says): one per anchor,
// with the count in the visible text and accessible name, or a single bare return arrow. An
// entry with no anchor on the page, cited in copies only, gets none, and no slot stays.
func TestBibliographyEntryBacklinks(t *testing.T) {
	p := landmarkPaper()
	p.doc.Citations = map[string]any{
		"links": []any{
			map[string]any{"id": int64(11), "entry": int64(1)},
			map[string]any{"id": int64(12), "entry": int64(2)},
			map[string]any{"id": int64(13), "entry": int64(1)},
		},
		"entries": []any{
			map[string]any{"id": int64(1), "key": "a", "blocks": []any{"e1"}},
			map[string]any{"id": int64(2), "key": "b", "blocks": []any{"e2"}},
		},
	}
	body := p.RenderNode("root")
	page := p.fillCitationBacklinks(body + anchors("13", "12", "11"))
	for _, want := range []string{
		`<span data-list-label="list" data-kind="text">[1]</span><span data-list-space data-join-cont data-kind="text"> </span><span data-join-cont data-kind="text">A. Author</span><span data-citation-backlinks>` +
			`<a data-citation-backref role="doc-backlink" href="#cite-13" aria-label="Back to citation 1 of 2 of reference 1">↩ 1</a> ` +
			`<a data-citation-backref role="doc-backlink" href="#cite-11" aria-label="Back to citation 2 of 2 of reference 1">↩ 2</a></span></p>`,
		`<span data-kind="text">[2] B. Author</span><span data-citation-backlinks>` +
			`<a data-citation-backref role="doc-backlink" href="#cite-12" aria-label="Back to citation of reference 2">↩</a></span></p>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %s in\n%s", want, page)
		}
	}
	if copies := p.fillCitationBacklinks(body); strings.Contains(copies, "citation-backlinks") {
		t.Errorf("uncited entries gained back links or kept a slot: %s", copies)
	}
	p = landmarkPaper()
	if strings.Contains(p.RenderNode("root"), `citation-backlinks`) {
		t.Error("a document without citations gained back links")
	}
}

// inBlocks makes the content lists the document's blocks, in reading order.
func inBlocks(p *Paper, lists ...[]*paperdoc.Span) {
	p.doc.Nodes = map[string]*paperdoc.Node{}
	p.doc.BlockOrder = nil
	for index, content := range lists {
		id := "block" + itoa(index)
		p.doc.Nodes[id] = &paperdoc.Node{ID: id, Type: "paragraph", Content: content}
		p.doc.BlockOrder = append(p.doc.BlockOrder, id)
	}
}

// One citation link is one printed link: its first written piece alone carries the anchor id,
// whether the other pieces follow it directly (ABB$^{+}$05), after a heading's line break, or in
// the next paragraph. The same span written twice still yields two ids, which the page refuses.
func TestCitationLinkPiecesShareOneAnchor(t *testing.T) {
	piece := func(value string) *paperdoc.Span {
		return testSpan(map[string]any{"type": "text", "text": value, "citation_link": int64(3)})
	}
	gap := testSpan(map[string]any{"type": "text", "text": " ", "line_break": true})
	abb, plus, year := piece("ABB"), piece("+"), piece("05")
	for _, tc := range []struct {
		name    string
		written [][]*paperdoc.Span
		anchors int
		later   int
	}{
		{"one run", [][]*paperdoc.Span{{abb, plus, year}}, 1, 0},
		{"a run after a line break", [][]*paperdoc.Span{{abb, gap, plus, year}}, 1, 1},
		{"a line break between", [][]*paperdoc.Span{{abb, gap, year}}, 1, 1},
		{"two paragraphs", [][]*paperdoc.Span{{abb}, {year}}, 1, 1},
		{"the same span twice", [][]*paperdoc.Span{{abb, plus}, {abb}}, 2, 0},
	} {
		p := citationPaper("entry")
		blocks := tc.written
		if tc.anchors == 2 {
			blocks = tc.written[:1]
		}
		inBlocks(p, blocks...)
		page := ""
		for _, content := range tc.written {
			page += p.spans(content)
		}
		if got := strings.Count(page, `id="cite-3"`); got != tc.anchors {
			t.Errorf("%s: %d anchor ids, want %d: %s", tc.name, got, tc.anchors, page)
		}
		if got := strings.Count(page, ` data-citation-cont`); got != tc.later {
			t.Errorf("%s: %d continuation marks, want %d: %s", tc.name, got, tc.later, page)
		}
		if first := strings.Index(page, `id="cite-3"`); first < 0 || first > strings.Index(page, ">ABB<") {
			t.Errorf("%s: the anchor is not the first piece: %s", tc.name, page)
		}
	}
}
