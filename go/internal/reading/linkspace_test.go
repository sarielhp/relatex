package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/textstyle"
)

// The space before an ocgx2 colour link (books/0005, b10: "visit \url{...}") reaches the
// reading on the tiny Dingbats space glyph ocgx2 sets at the link's start, and the
// retained occurrence ranges skip that glyph's slot: the author's glue rides on the
// skipped item, so the range's first item (the URL's first glyph) carries it as its
// space, as plain hyperref attaches it. Without the carry the document joins "visit"
// and the URL with no boundary the PDF prints.
//
// linkSpaceContent reads "visit" (slot 1) and the URL (slot 3); prev is slot 2. When
// shipped, slot 2 is listed among the input occurrences, so neverShipped sees it
// shipped somewhere, though this read does not pass through it (the ranges here skip
// slot 2 either way, as the retained ranges do for the ocgx2 space glyph).
func linkSpaceContent(t *testing.T, prev *FlowItem, shipped bool) []*Span {
	t.Helper()
	roman := map[string]any{"font_id": int64(1), "family": "lmr", "series": "m", "shape": "n", "generic": "serif"}
	mono := map[string]any{"font_id": int64(2), "family": "lmtt", "series": "m", "shape": "n", "generic": "monospace"}
	e := testEvidence(nil, nil)
	e.textStyles = testCatalog(textstyle.Catalog{1: roman, 2: mono})
	owner := &FlowCandidate{Entity: int64(1), Role: "paragraph", Owner: int64(7), Seq: int64(10), Items: []*FlowItem{
		{Type: "text", Text: "visit", HasText: true, HasSpace: true, Style: int64(1), HasStyle: true},
		prev,
		{Type: "text", Text: "https", HasText: true, HasSpace: true, Style: int64(2), HasStyle: true, ExternalLinkRaw: int64(1), HasExternalLink: true},
	}}
	e.input.FlowCandidates = append(e.input.FlowCandidates, owner)
	e.owners.Set(owner.Owner, owner)
	e.externalLinks = map[int64]*ExternalLink{1: {Seq: int64(5)}}
	if shipped {
		e.input.FlowOccurrences = append(e.input.FlowOccurrences,
			FlowOccurrence{Owner: int64(7), Seq: int64(11), First: 2, Last: 2, Page: int64(1)})
	}
	if err := e.initInventories(e.input); err != nil {
		t.Fatal(err)
	}
	records := []FlowOccurrence{
		{Owner: int64(7), Seq: int64(11), First: 1, Last: 1, Page: int64(1)},
		{Owner: int64(7), Seq: int64(13), First: 3, Last: 3, Page: int64(1)},
	}
	for _, record := range records {
		if err := e.observe(record); err != nil {
			t.Fatal(err)
		}
	}
	if len(e.blocks) != 1 {
		t.Fatalf("blocks = %d, want 1", len(e.blocks))
	}
	return e.blocks[0].Content
}

func linkSpacePrev(text string) *FlowItem {
	return &FlowItem{Type: "text", Text: text, HasText: true, Space: " ", HasSpace: true, Font: 19, HasFont: true, ExternalLinkRaw: int64(1), HasExternalLink: true}
}

func TestLinkStartSpaceCarriedOverSkippedSlot(t *testing.T) {
	content := linkSpaceContent(t, linkSpacePrev(" "), false)
	if len(content) != 2 || content[0].Text != "visit" || content[1].Text != " https" {
		t.Fatalf("spans = %+v, want visit + the URL carrying its leading space", content)
	}
}

// A slot that ships (it is among the input occurrences) is no skipped ocgx2 glyph:
// its space is not carried onto the next range's first item.
func TestLinkStartSpaceNotCarriedOverShippedSlot(t *testing.T) {
	content := linkSpaceContent(t, linkSpacePrev(" "), true)
	if len(content) != 2 || content[0].Text != "visit" || content[1].Text != "https" {
		texts := []string{}
		for _, span := range content {
			texts = append(texts, span.Text)
		}
		t.Fatalf("spans = %q, want the URL with no carried space", texts)
	}
}

// Only a whitespace-only skipped slot carries its glue: a skipped slot holding real
// text keeps its space to itself, never lending it to the next range's first item.
func TestLinkStartSpaceNotCarriedOverNonWhitespaceSlot(t *testing.T) {
	content := linkSpaceContent(t, linkSpacePrev("."), false)
	if len(content) != 2 || content[0].Text != "visit" || content[1].Text != "https" {
		t.Fatalf("spans = %+v, want visit + the URL with no carried space", content)
	}
}
