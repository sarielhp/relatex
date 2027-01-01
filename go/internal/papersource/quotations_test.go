package papersource

import (
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

func quotationTestSource(records ...OwnerStreamRecord) *Source {
	return &Source{ownerHints: ownerHints{quotations: readQuotations(records)}}
}

func quotationRecord(end string, id int64) OwnerStreamRecord {
	return OwnerStreamRecord{Kind: "range", Name: quotationRange, Type: end, Owner: id}
}

func paragraphRecord(owner int64) OwnerStreamRecord {
	return OwnerStreamRecord{Kind: "flow_candidate", Owner: owner}
}

func childTypes(document *paperdoc.Document, id string) []string {
	var found []string
	for _, child := range document.Nodes[id].Children {
		found = append(found, document.Nodes[child].Type)
	}
	return found
}

// Two quotations beside each other stay two, one inside the other is its child, and a block without records between two quoted ones is quoted.
func TestTheBlocksOfAQuotationAreItsChildren(t *testing.T) {
	s := quotationTestSource(paragraphRecord(1), quotationRecord("begin", 1), paragraphRecord(2), paragraphRecord(3), quotationRecord("end", 1),
		quotationRecord("begin", 2), paragraphRecord(4), quotationRecord("begin", 3), paragraphRecord(5), quotationRecord("end", 3),
		quotationRecord("end", 2), paragraphRecord(6))
	document := frameTestDocument(frameParagraph("a", ownFlow(1), "a"), frameParagraph("b", ownFlow(2), "b"), frameParagraph("x", nil, "x"),
		frameParagraph("c", ownFlow(3), "c"), frameParagraph("d", ownFlow(4), "d"), frameParagraph("e", ownFlow(5), "e"), frameParagraph("f", ownFlow(6), "f"))
	document.Root = "root"
	s.quoteBlocks(document)
	if got := childTypes(document, "root"); !slices.Equal(got, []string{"paragraph", "quote", "quote", "paragraph"}) {
		t.Fatalf("root: %v", got)
	}
	first, second := document.Nodes["root"].Children[1], document.Nodes["root"].Children[2]
	if got := document.Nodes[first].Children; !slices.Equal(got, []string{"b", "x", "c"}) {
		t.Errorf("first quotation: %v", got)
	}
	if got := childTypes(document, second); !slices.Equal(got, []string{"paragraph", "quote"}) {
		t.Errorf("second quotation: %v", got)
	}
}

// The label of an item stands in its first block: a quotation that begins an item stays the item's text, one behind it is quoted. A float
// and a note stay outside.
func TestAQuotationThatBeginsAnItemIsTheItem(t *testing.T) {
	s := quotationTestSource(quotationRecord("begin", 1), paragraphRecord(1), quotationRecord("end", 1), paragraphRecord(2),
		quotationRecord("begin", 2), paragraphRecord(3), paragraphRecord(4), quotationRecord("end", 2))
	document := frameTestDocument()
	addList(document, "list", frameParagraph("one", ownFlow(1), "one"), frameParagraph("two", ownFlow(2), "two"))
	document.Nodes["three"] = frameParagraph("three", ownFlow(3), "three")
	document.Nodes["itwo"].Children = append(document.Nodes["itwo"].Children, "three")
	document.Nodes["note"] = &paperdoc.Node{ID: "note", Type: "note", Children: []string{"four"}}
	document.Nodes["four"] = frameParagraph("four", ownFlow(4), "four")
	document.Nodes["root"].Children = append(document.Nodes["root"].Children, "note")
	document.Root = "root"
	s.quoteBlocks(document)
	if one, two := childTypes(document, "ione"), childTypes(document, "itwo"); !slices.Equal(one, []string{"paragraph"}) || !slices.Equal(two, []string{"paragraph", "quote"}) {
		t.Errorf("items: %v, %v", one, two)
	}
	if got := childTypes(document, "root"); !slices.Equal(got, []string{"ordered_list", "note"}) || !slices.Equal(childTypes(document, "note"), []string{"paragraph"}) {
		t.Errorf("root: %v", got)
	}
}

func textItems(text string) []OwnerFlowItem {
	var items []OwnerFlowItem
	for _, letter := range text {
		if letter != ' ' {
			items = append(items, OwnerFlowItem{Type: "text", Text: string(letter)})
		}
	}
	return items
}

// setParagraph are the records of a paragraph, whose own glyphs carry the number of a candidate.
func setParagraph(owner, candidate, glyphs int64, items []OwnerFlowItem) []OwnerStreamRecord {
	return []OwnerStreamRecord{{Kind: "flow_candidate", Group: "paragraph", Owner: owner, Items: items}, {Kind: candidateRecord, Owner: candidate, Last: glyphs, Name: ownText(items, glyphs)}}
}

// ownText is the text TeX tells of a paragraph's own glyphs, known here where all its items are its own.
func ownText(items []OwnerFlowItem, glyphs int64) string {
	var text strings.Builder
	for _, item := range items {
		text.WriteString(" " + item.Text)
	}
	if int64(len(solid(text.String()))) != glyphs {
		return ""
	}
	return text.String()
}

// printedPage are the records of a page: of each candidate, the first and the last glyph.
func printedPage(runs ...int64) []OwnerStreamRecord {
	var records []OwnerStreamRecord
	for run := range slices.Chunk(runs, 3) {
		records = append(records, OwnerStreamRecord{Kind: occurrenceRecord, Owner: run[0], First: run[1], Last: run[2]})
	}
	return records
}

// beamer's quotation is a box in the paragraph of the words before and behind it: three paragraphs, the middle one quoted, a formula included.
func TestAQuotationInsideAParagraphPartsIt(t *testing.T) {
	quoted := append(textItems("to be"), OwnerFlowItem{Type: "math"})
	whole := slices.Concat(textItems("he said"), quoted, textItems("then"))
	s := quotationTestSource(slices.Concat([]OwnerStreamRecord{quotationRecord("begin", 1)}, setParagraph(2, 12, 4, quoted), []OwnerStreamRecord{quotationRecord("end", 1)},
		setParagraph(3, 13, 10, whole), printedPage(13, 1, 6, 12, 1, 4, 13, 7, 10))...)
	math, first, last := "m", "he said to be ", " then"
	node := frameParagraph("p", []any{[]any{int64(3), int64(1), int64(len(whole))}})
	node.Content = []*paperdoc.Span{{Type: "text", Text: &first}, {Type: "math", Node: &math}, {Type: "text", Text: &last}}
	node.Children = []string{"m"}
	document := frameTestDocument(node)
	document.Nodes["m"] = &paperdoc.Node{ID: "m", Type: "math"}
	document.Root = "root"
	s.quoteBlocks(document)
	children := document.Nodes["root"].Children
	if got := childTypes(document, "root"); !slices.Equal(got, []string{"paragraph", "quote", "paragraph"}) {
		t.Fatalf("root: %v", got)
	}
	said, words := document.Nodes[children[0]], document.Nodes[document.Nodes[children[1]].Children[0]]
	if *said.Content[0].Text != "he said" || *words.Content[0].Text != "to be " || !slices.Equal(words.Children, []string{"m"}) || *document.Nodes[children[2]].Content[0].Text != "then" {
		t.Errorf("parts: %q, %q %v", *said.Content[0].Text, *words.Content[0].Text, words.Children)
	}
}

// A proof TeX opened inside a quotation is quoted, one that begins with a quotation is not; the rows of an aligned display, recorded at the
// end, are where the display is; a quotation around the abstract is none; a table with a quoted cell is not quoted.
func TestWhatAQuotationHolds(t *testing.T) {
	context := func(entity int64) OwnerStreamRecord { return OwnerStreamRecord{Kind: contextRecord, Owner: entity} }
	s := quotationTestSource(quotationRecord("begin", 1), paragraphRecord(1), quotationRecord("end", 1),
		quotationRecord("begin", 2), context(10), paragraphRecord(2), OwnerStreamRecord{Kind: displayRecord, Owner: 11}, quotationRecord("end", 2),
		context(12), context(13), quotationRecord("begin", 3), paragraphRecord(3), quotationRecord("end", 3),
		quotationRecord("begin", 4), paragraphRecord(5), quotationRecord("end", 4), OwnerStreamRecord{Kind: "flow_candidate", Owner: 4, Context: 11})
	opened := func(id, context, child string) *paperdoc.Node { // the print tree's entity is another number
		return &paperdoc.Node{ID: id, Type: "proof", Children: []string{child}, Provenance: paperdoc.Provenance{InspectionKey: "main/structure:" + context},
			Extra: map[string]any{"provenance": map[string]any{"entity": int64(12)}}}
	}
	table := frameParagraph("table", ownFlow(5))
	table.Content = []*paperdoc.Span{{Type: "table_grid"}}
	document := frameTestDocument(frameParagraph("abstract", ownFlow(1), "a"), opened("inside", "10", "two"),
		&paperdoc.Node{ID: "display", Type: "display_math", Extra: map[string]any{"provenance": map[string]any{"flow": ownFlow(4)}}},
		opened("around", "12", "three"), table)
	document.Nodes["two"], document.Nodes["three"] = frameParagraph("two", ownFlow(2), "b"), frameParagraph("three", ownFlow(3), "c")
	document.Root, document.Frontmatter = "root", &frontpage.Frontmatter{AbstractBlocks: []string{"abstract"}}
	s.quoteBlocks(document)
	if got := childTypes(document, "root"); !slices.Equal(got, []string{"paragraph", "quote", "proof", "paragraph"}) {
		t.Fatalf("root: %v", got)
	}
	if got := document.Nodes[document.Nodes["root"].Children[1]].Children; !slices.Equal(got, []string{"inside", "display"}) || document.Nodes["around"].Children[0] != "three" {
		t.Errorf("quoted: %v", got)
	}
}

// The place of a box in a paragraph is where its glyphs are printed: not the first equal words, and no place at all for a paragraph printed
// beside another one that begins with the same words. A display between two paragraphs of a quotation belongs to it.
func TestWhereAQuotationStandsInAParagraph(t *testing.T) {
	yes, display := textItems("yes"), []OwnerFlowItem{{Type: "math"}, {Type: "math"}}
	open := []OwnerStreamRecord{quotationRecord("begin", 1)}
	ended := []OwnerStreamRecord{quotationRecord("end", 1)}
	for name, test := range map[string]struct {
		records []OwnerStreamRecord
		want    [][2]int64
	}{
		"the later words": {slices.Concat(open, setParagraph(2, 12, 3, yes), ended, setParagraph(3, 13, 7, textItems("yes he yes so")),
			printedPage(13, 1, 5, 12, 1, 3, 13, 6, 7)), [][2]int64{{6, 8}}},
		"behind a box with words": {slices.Concat(open, setParagraph(2, 12, 3, yes), ended, setParagraph(3, 13, 7, textItems("well yes yes so")),
			printedPage(99, 1, 4, 13, 1, 3, 12, 1, 3, 13, 4, 5)), [][2]int64{{8, 10}}},
		"before a box with words": {slices.Concat(open, setParagraph(2, 12, 3, yes), ended, setParagraph(3, 13, 3, textItems("well yes")),
			printedPage(12, 1, 3, 99, 1, 4, 13, 1, 3)), nil},
		"in a page of its own": {slices.Concat([]OwnerStreamRecord{{Kind: candidateRecord, Owner: 99, Last: 4, Name: "we ll"}}, open, setParagraph(2, 12, 3, yes), ended,
			setParagraph(3, 13, 5, textItems("wellyesso")), printedPage(99, 1, 4, 13, 1, 3, 12, 1, 3, 13, 4, 5)), nil},
		"beside a list that keeps its words": {slices.Concat([]OwnerStreamRecord{{Kind: candidateRecord, Owner: 99, Last: 4, Name: "item"}}, open, setParagraph(2, 12, 3, yes), ended,
			setParagraph(3, 13, 5, textItems("soyesend")), printedPage(13, 1, 2, 12, 1, 3, 99, 1, 4, 13, 3, 5)), [][2]int64{{3, 5}}},
		"before a slide with the same words": {slices.Concat([]OwnerStreamRecord{{Kind: candidateRecord, Owner: 98, Last: 3, Name: "yes"}, {Kind: candidateRecord, Owner: 99, Last: 1, Name: "B"}},
			open, setParagraph(2, 12, 4, textItems("yes.")), ended, setParagraph(3, 13, 2, textItems("soyes.")), printedPage(13, 1, 2, 12, 1, 4, 98, 1, 3, 99, 1, 1)), [][2]int64{{3, 6}}},
		"beside a column with the same words": {slices.Concat(open, setParagraph(2, 12, 3, yes), ended, setParagraph(3, 13, 6, textItems("yesyesyes")),
			open, setParagraph(4, 14, 3, yes), ended, printedPage(13, 1, 3, 12, 1, 3, 13, 4, 6, 14, 1, 3)), [][2]int64{{4, 6}}},
		"in a listing with the same words": {slices.Concat(open, setParagraph(2, 12, 3, yes), ended, setParagraph(5, 15, 2, textItems("soyes")),
			[]OwnerStreamRecord{{Kind: "flow_candidate", Group: "paragraph", Owner: 3, Items: yes}}, printedPage(15, 1, 2, 12, 1, 3, 99, 1, 3)), nil},
		"at the head": {slices.Concat(open, setParagraph(2, 12, 3, yes), ended, setParagraph(3, 13, 2, textItems("yes so")),
			printedPage(12, 1, 3, 13, 1, 2)), [][2]int64{{1, 3}}},
		"beside it": {slices.Concat(open, setParagraph(2, 12, 3, yes), ended, setParagraph(3, 13, 5, textItems("yes so")),
			printedPage(12, 1, 3, 13, 1, 5)), nil},
		"nothing but the box": {slices.Concat(open, setParagraph(2, 12, 3, yes), ended, []OwnerStreamRecord{{Kind: "flow_candidate", Group: "paragraph", Owner: 3, Items: yes}},
			printedPage(12, 1, 3)), [][2]int64{{1, 3}}},
		"a small page alone": {slices.Concat(open, setParagraph(2, 12, 3, yes), setParagraph(4, 14, 2, textItems("so")), ended, setParagraph(5, 15, 4, textItems("said")),
			[]OwnerStreamRecord{{Kind: "flow_candidate", Group: "paragraph", Owner: 3, Items: slices.Concat(yes, textItems("so"), display, textItems("said"))}},
			printedPage(12, 1, 3, 14, 1, 2, 15, 1, 4)), [][2]int64{{1, 3}, {4, 5}}},
		"around a display": {slices.Concat(open, setParagraph(2, 12, 3, yes), setParagraph(4, 14, 2, textItems("so")), ended,
			setParagraph(3, 13, 4, slices.Concat(textItems("he"), yes, display, textItems("so me"))), printedPage(13, 1, 2, 12, 1, 3, 14, 1, 2, 13, 3, 4)), [][2]int64{{3, 5}, {6, 7}, {8, 9}}},
	} {
		var got [][2]int64
		for _, run := range readQuotations(test.records).boxed[3] {
			got = append(got, [2]int64{run.first, run.last})
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("%s: %v, want %v", name, got, test.want)
		}
	}
}
