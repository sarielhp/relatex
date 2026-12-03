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
	return &Paper{root: "../../..", doc: paperdoc.FromMap(merged), raw: merged}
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
