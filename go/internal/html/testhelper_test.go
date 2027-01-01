package html

import (
	"maps"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func testPaper(document, nodes map[string]any) *Paper {
	merged := maps.Clone(document)
	if merged == nil {
		merged = map[string]any{}
	}
	if nodes != nil {
		merged["nodes"] = nodes
	}
	doc := paperdoc.FromMap(merged)
	if doc.Root == "" && len(doc.Nodes) > 0 {
		addSections(doc)
	}
	return &Paper{root: "../../..", doc: doc, raw: merged, nestedRules: outerRules{}}
}

// addSections gives a document without a tree the one the converter builds: a section for each heading, in those of higher counters.
func addSections(doc *paperdoc.Document) {
	doc.Root = "tree"
	ranks := map[string]int{"part": 1, "chapter": 2, "section": 3, "subsection": 4, "subsubsection": 5, "paragraph": 6}
	open, depths := []*paperdoc.Node{{ID: doc.Root, Type: "document"}}, []int{0}
	doc.Nodes[doc.Root] = open[0]
	for _, id := range doc.MainBlockOrder {
		node := doc.Nodes[id]
		if node == nil {
			continue
		}
		if node.Type == "heading" {
			rank := ranks["section"]
			if node.Semantics != nil && node.Semantics.Counter != nil && ranks[*node.Semantics.Counter] > 0 {
				rank = ranks[*node.Semantics.Counter]
			}
			for depths[len(depths)-1] >= rank {
				open, depths = open[:len(open)-1], depths[:len(depths)-1]
			}
			section := &paperdoc.Node{ID: "section-" + id, Type: "section"}
			doc.Nodes[section.ID] = section
			open[len(open)-1].Children = append(open[len(open)-1].Children, section.ID)
			open, depths = append(open, section), append(depths, rank)
		}
		open[len(open)-1].Children = append(open[len(open)-1].Children, id)
	}
}

func testDoc(document map[string]any) *paperdoc.Document { return paperdoc.FromMap(document) }

func testNode(node map[string]any) *paperdoc.Node { return paperdoc.NodeFromMap(node) }

func testSpan(span map[string]any) *paperdoc.Span { return paperdoc.SpanFromMap(span) }

func testCell(cell map[string]any) *paperdoc.Cell { return paperdoc.CellFromMap(cell) }

func testSpans(content []any) []*paperdoc.Span {
	result := make([]*paperdoc.Span, len(content))
	for index, item := range content {
		result[index] = paperdoc.SpanFromMap(asMap(item))
	}
	return result
}
