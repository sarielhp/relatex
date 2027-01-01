package papersource

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/glyphowner"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// PageListFile is the reconcile stage's record of where each page of the print PDF begins in the
// reading order (plan accessibility A8 and B1): the EPUB package marks each page there and lists
// the marks in its page-list navigation.
const PageListFile = "page-list.json"

// PageListVersion is the schema of PageListFile.
const PageListVersion = "page-list-1"

// printedLabelLimit bounds a printed page number: \thepage of a real document is a few characters.
const printedLabelLimit = 40

// addPrintedShadow reports, one diagnostic per fact kind, how the collector's printed facts compare
// with the readings of the same facts.
func (s *Source) addPrintedShadow(shadows []PrintedShadowReport) {
	for _, shadow := range shadows {
		s.diagnostics.Add("collector.printed_shadow", shadow.Message, nil)
		if shadow.Code != "" {
			s.addDisagreements(shadow.Code, shadow.Disagreements)
		}
	}
}

// addDisagreements reports each fact whose printed value, which the product uses, differs from the legacy derivation
// (decision 196): the two readings of the page disagree, and the choice is never made silently.
func (s *Source) addDisagreements(code string, disagreements []reading.Disagreement) {
	for _, found := range disagreements {
		s.diagnostics.Add(code, fmt.Sprintf("%s: printed %q, derived %q; the printed value is used", found.What, found.Printed,
			found.Derived), nil)
	}
}

// blockPageSets are the pages of each reading block that names its pages, by block id.
func blockPageSets(rv ReadingView) map[string][]int64 {
	sets := map[string][]int64{}
	for _, block := range rv.Blocks {
		for _, number := range block.Pages {
			if number > 0 {
				sets[block.ID] = append(sets[block.ID], number)
			}
		}
	}
	return sets
}

// printedLabels are the printed page numbers (\thepage as each page shipped, the collector's
// page records of type number, as \pageref reads them) by physical page; nil when the stream records
// none, or a page twice.
func printedLabels(labels map[int64]string) map[int64]string {
	if len(labels) == 0 {
		return nil
	}
	return labels
}

// PageList is PageListFile's typed content: for each page of the PDF in order, its label (the
// printed number when the stream records every page's, else the physical one) and the main-text
// block the page begins in: the first block after the previous page's that is set on the page, else
// the first that begins after it (a page of floats or a page the previous block fills). A page
// after the last block (floats, an empty page) begins at the end of the text: its node is "", so
// every page of the PDF is listed (decision 130). labels is "printed" or "physical".
//
// A page that begins inside its block also records where in the block's text it begins, from the
// glyph owners' alignment (pageoffsets.go): the EPUB package marks that exact word inline
// (decision 094 item 1, 2026-12-10), or immediately before the descendant element it begins at
// when its first glyphs are that element's; the web page keeps the block marker. owners is nil on a
// build without a glyph map, and then no page carries an offset.
func (s *Source) PageList(document *paperdoc.Document, owners *glyphowner.Owners) PageList {
	blocks, last := s.pageBlocks(document, owners)
	labels, kind := s.pageLabels, "printed"
	if labels == nil {
		kind = "physical"
	}
	entries := []PageEntry{}
	cursor := 0
	for page := int64(1); page <= max(last, s.pdfPages()); page++ {
		if page > last {
			entries = append(entries, PageEntry{Page: page, Label: pageLabel(labels, page), Node: ""})
			continue
		}
		at := slices.IndexFunc(blocks[cursor:], func(b pageBlock) bool { return slices.Contains(b.pages, page) })
		if at < 0 {
			at = slices.IndexFunc(blocks[cursor:], func(b pageBlock) bool { return slices.Min(b.pages) > page })
		}
		if at < 0 {
			// No block left holds it: the page is marked at the end of the text, unless it resumes a paragraph.
			entries = append(entries, PageEntry{Page: page, Label: pageLabel(labels, page), Node: ""})
			continue
		}
		cursor += at
		entry := PageEntry{Page: page, Label: pageLabel(labels, page), Node: blocks[cursor].node}
		if start, ok := blocks[cursor].starts[page]; ok && (start.Offset > 0 || start.Before != "") && slices.Min(blocks[cursor].pages) < page {
			entry.TextOffset, entry.Word, entry.Before, entry.Split = start.Offset, start.Word, start.Before, start.Split
			if start.Split {
				s.diagnostics.Add("pagelist.split_formula", fmt.Sprintf("page %d begins inside formula %s", page, start.Before), nil)
			}
		}
		entries = append(entries, entry)
	}
	s.resumePastFloats(document, owners, blocks, entries)
	return PageList{SchemaVersion: PageListVersion, Labels: kind, Pages: entries}
}

// pageBlock is a main-text block with the pages it is set on and, for a paragraph spanning pages,
// where in its text each later page begins.
type pageBlock struct {
	node   string
	pages  []int64
	starts map[int64]pageTextStart
}

// pageBlocks are the document's main-text blocks set on some page, in reading order, with the last
// page any of them is set on.
func (s *Source) pageBlocks(document *paperdoc.Document, owners *glyphowner.Owners) ([]pageBlock, int64) {
	blocks := []pageBlock{}
	last := int64(0)
	if document == nil {
		return blocks, last
	}
	wanted := map[string]bool{}
	for _, id := range document.MainBlockOrder {
		pages := s.pageSets[nodeInspectionKey(document.Nodes[id])]
		if len(pages) == 0 {
			continue
		}
		blocks = append(blocks, pageBlock{node: id, pages: pages})
		if len(pages) > 1 && document.Nodes[id] != nil && document.Nodes[id].Type == "paragraph" {
			wanted[id] = true
		}
		last = max(last, slices.Max(pages))
	}
	starts := pageTextStarts(document, wanted, owners)
	for at := range blocks {
		if found, ok := starts[blocks[at].node]; ok {
			blocks[at].starts = found
		}
	}
	return blocks, last
}

// pdfPages is the PDF's physical page count (its page-count proof), 0 when it was not counted.
func (s *Source) pdfPages() int64 {
	if s.pageCountProof == nil {
		return 0
	}
	return s.pageCountProof.Pages
}

// pageLabel is the page's printed number, white space collapsed; the physical number when the
// page printed none or something too long to be a page number.
func pageLabel(labels map[int64]string, page int64) string {
	label := strings.Join(strings.Fields(labels[page]), " ")
	if label == "" || len(label) > printedLabelLimit {
		return strconv.FormatInt(page, 10)
	}
	return label
}
