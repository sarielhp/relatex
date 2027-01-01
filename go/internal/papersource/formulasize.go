package papersource

import (
	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// markFormulaSizes records the size TeX printed a formula in, where the words before it and after it have two sizes and the formula has the
// smaller one: the page gives a formula the larger size of its neighbours (html/mathsize.go), and the ± of
// 82.61{\tiny$\pm$0.29} stood as large as the 82.61 (papers3/0789).
func (s *Source) markFormulaSizes(document *paperdoc.Document) error {
	if _, ok := s.manifest[s.streamPath+".glyphs.jsonl"]; !ok {
		return nil
	}
	smaller := map[*paperdoc.Node]int64{}
	for _, node := range document.Nodes {
		if node != nil {
			eachContentList(node.Content, func(list []*paperdoc.Span) { formulasBetweenSizes(document, list, smaller) })
		}
	}
	if len(smaller) == 0 {
		return nil
	}
	owners := formulaNodes(document, s.retention)
	glyphs := map[int64][]mathml.PrintedGlyph{}
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		addPrintedGlyphs(page, func(formula int64) (int64, bool) {
			owner, ok := owners.of(formula)
			return owner, ok && len(owners.nodes[owner]) == 1 && smaller[owners.nodes[owner][0]] > 0
		}, glyphs)
		return true, nil
	})
	for formula, printed := range glyphs {
		node := owners.nodes[formula][0]
		if size := mathml.ReadTextSize(mathml.ParsePaper(*node.MathML), printed); size == smaller[node] {
			node.TextSizeSP = &size
		}
	}
	return err
}

// formulasBetweenSizes finds the formulas between words of two sizes, with the smaller size.
func formulasBetweenSizes(document *paperdoc.Document, list []*paperdoc.Span, found map[*paperdoc.Node]int64) {
	for index, span := range list {
		if span == nil || span.Type != "math" || span.Node == nil {
			continue
		}
		before, after := paperdoc.TextSizesBeside(list, index)
		node := document.Nodes[*span.Node]
		if before == after || min(before, after) == 0 || node == nil || node.MathML == nil {
			continue
		}
		found[node] = min(before, after)
	}
}

// eachContentList visits a list of spans and those of the cells of its tables.
func eachContentList(content []*paperdoc.Span, visit func([]*paperdoc.Span)) {
	visit(content)
	for _, span := range content {
		if span == nil || span.Type != "table_grid" || span.Grid == nil {
			continue
		}
		for _, cell := range span.Grid.Cells {
			if cell != nil {
				eachContentList(cell.Content, visit)
			}
		}
	}
}
