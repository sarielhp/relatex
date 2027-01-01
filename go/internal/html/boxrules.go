package html

import "github.com/sarielhp/relatex/internal/paperdoc"

// leastBoxRules is how many rules of one width across a page stand for algorithms set in a box: one above it, one below its title and one
// at its end.
const leastBoxRules = 3

// boxRules is the width of the rules of algorithms that stand in no float but in a narrower box, as two of them beside each other
// (papers3/0789): their lines have the width of the text on the page, and so have their rules. It is read once from the document.
func (p *Paper) boxRules() []int64 {
	if p.boxed != nil || p.doc == nil {
		return p.boxed
	}
	counts, inProgram := map[int64]int{}, map[int64]bool{}
	for _, node := range p.doc.Nodes {
		if node == nil || node.Type != "paragraph" {
			continue
		}
		for _, span := range node.Content {
			if span != nil && paperdoc.AcrossRule(span) && span.Extra["frame_hidden"] != true && *span.HeightSP+*span.DepthSP <= maxAcrossRuleHeight {
				counts[*span.WidthSP]++
				inProgram[*span.WidthSP] = inProgram[*span.WidthSP] || len(node.ProgramLines) > 0
			}
		}
	}
	p.boxed = []int64{}
	for width, count := range counts {
		if count >= leastBoxRules && inProgram[width] {
			p.boxed = append(p.boxed, width)
		}
	}
	return p.boxed
}
