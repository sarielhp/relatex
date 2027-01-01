package html

import (
	"slices"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// authorRowCSS sets the paragraphs of a row of boxes (paperdoc.Node.Beside) beside each other as far as the page is wide.
const authorRowCSS = `.box-row { display: flex; flex-wrap: wrap; justify-content: space-evenly; align-items: flex-start; column-gap: 1.5em; }
.box-row > .paragraph, .box-row .table-scroll { min-width: 0; max-width: 100%; width: auto; }
.box-row.number-left, .box-row.number-right { display: grid; align-items: center; column-gap: .5em; }
.number-left { grid-template-columns: minmax(max-content, 1fr) minmax(0, auto) minmax(0, 1fr); }
.number-right { grid-template-columns: minmax(0, 1fr) minmax(0, auto) minmax(max-content, 1fr); }
.number-right > :first-child { grid-column: 2; }
.number-right > :last-child { grid-column: 3; justify-self: end; }
`

// boxRows puts each run of children printed beside each other in a row, in the markup before and behind the children.
func (p *Paper) boxRows(node *paperdoc.Node, before, after map[int]string) {
	beside := func(index int) bool {
		child := p.doc.Nodes[node.Children[index]]
		return child != nil && child.Beside
	}
	for index := 1; index < len(node.Children); index++ {
		if !beside(index) {
			continue
		}
		first := index - 1
		for index+1 < len(node.Children) && beside(index+1) {
			index++
		}
		before[first] += `<div class="box-row` + p.numberSide(node.Children[first:index+1]) + `">`
		after[index] = "</div>" + after[index]
	}
}

// numberSide is the class of a row of a picture and the number of its display, by the side of the number; empty for a row of boxes.
func (p *Paper) numberSide(row []string) string {
	pictures := func(id string) bool {
		return slices.ContainsFunc(p.node(id).Content, func(span *paperdoc.Span) bool { return span.Type == "image" })
	}
	switch {
	case len(row) == 2 && pictures(row[1]):
		return " number-left"
	case len(row) == 2 && pictures(row[0]):
		return " number-right"
	}
	return ""
}

func (p *Paper) boxRowCSS() string {
	if p.doc != nil {
		for _, node := range p.doc.Nodes {
			if node != nil && node.Beside {
				return authorRowCSS
			}
		}
	}
	return ""
}
