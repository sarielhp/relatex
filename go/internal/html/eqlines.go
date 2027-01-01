package html

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/mathexport"
)

// equationLine is the place of a display in an equation TeX set over several rows of an align.
type equationLine struct {
	line, of int
	number   string
}

// equationLines are the rows of the document's numbered equations of several rows, by block, read once. Each row of an align
// is a display of its own; one whose left side is empty goes on with the display before it. When one row of such a run
// has a number (the author took it from the others), it numbers them all, and a listener must be told: "Equation (3.7),
// line 1 of 3". A run without a number, or with several, has no such names. A display that starts with a relation or a sum's sign
// goes on as well with the display before it, however TeX aligned the two (an align with everything right of its point, a multline).
func (p *Paper) equationLines() map[string]equationLine {
	if p.eqLines != nil {
		return p.eqLines
	}
	p.eqLines = map[string]equationLine{}
	for _, parent := range p.doc.Nodes {
		if parent == nil {
			continue
		}
		run, anchored := []string{}, false
		for _, child := range parent.Children {
			aligned, leftEmpty := p.alignedRow(child)
			if len(run) == 0 || !p.goesOn(child) && !(leftEmpty && anchored) {
				p.nameLines(run)
				run, anchored = run[:0], aligned && !leftEmpty
			}
			if p.isDisplay(child) {
				run = append(run, child)
			}
		}
		p.nameLines(run)
	}
	return p.eqLines
}

// alignedRow is whether a block is one row of an aligned display, and whether it can go on with a row that has something
// left of the alignment point: the cell left of its own is empty and the one right of it is not.
func (p *Paper) alignedRow(identifier string) (aligned, leftEmpty bool) {
	node := p.doc.Nodes[identifier]
	if node == nil || node.Type != "display_math" {
		return false, false
	}
	content := p.contentWithoutFormulaPictures(node.Content)
	if len(content) != 1 || content[0].Node == nil {
		return false, false
	}
	formula := p.node(*content[0].Node).MathML
	if formula == nil || !strings.Contains(*formula, "<mtable") {
		return false, false
	}
	row := onlyRow(mathexport.ParsePaper(*formula))
	if row == nil {
		return false, false
	}
	cells := row.Elements()
	first := slices.IndexFunc(cells, func(cell *mathexport.Node) bool { return cell.Get("columnalign") == "right" })
	if first < 0 || first+1 >= len(cells) || cells[first+1].Get("columnalign") != "left" {
		return false, false
	}
	return true, mathexport.AltText(cells[first]) == "" && mathexport.AltText(cells[first+1]) != ""
}

// goesOnSigns start the second line of an equation. A minus sign, an arrow and < start a statement of its own as well (−x, ⇒ y = 2, <u, v>).
const goesOnSigns = "=≠≡≈≃≅∼≤≥⩽⩾≦≧≪≫≺≻⊂⊆⊃⊇+×⋅"

func (p *Paper) isDisplay(identifier string) bool {
	node := p.doc.Nodes[identifier]
	return node != nil && node.Type == "display_math"
}

// goesOn tells that the first printed sign of a display is one that joins it to what is before.
func (p *Paper) goesOn(identifier string) bool {
	if !p.isDisplay(identifier) {
		return false
	}
	content := p.contentWithoutFormulaPictures(p.doc.Nodes[identifier].Content)
	if len(content) != 1 || content[0].Node == nil {
		return false
	}
	formula := p.node(*content[0].Node).MathML
	return formula != nil && startsWithJoin(mathexport.ParsePaper(*formula))
}

func startsWithJoin(math *mathexport.Node) bool {
	inNumber := false
	for _, node := range math.Descendants() {
		switch {
		case node.Name == "mtd":
			inNumber = node.Get("intent") == ":equation-label"
		case inNumber || len(node.Elements()) > 0:
		case node.Name == "mi" || node.Name == "mn" || node.Name == "mtext" || node.Name == "mo":
			if sign := strings.TrimSpace(strings.Join(node.Texts(), "")); sign != "" {
				return node.Name == "mo" && strings.Contains(goesOnSigns, sign)
			}
		}
	}
	return false
}

// onlyRow is the row of a formula that is a table of one row, nil for any other.
func onlyRow(math *mathexport.Node) *mathexport.Node {
	node := math
	for node != nil && node.Name != "mtable" {
		children := node.Elements()
		if len(children) == 0 || node.Name != "semantics" && len(children) != 1 {
			return nil
		}
		node = children[0]
	}
	if node == nil || len(node.Elements()) != 1 {
		return nil
	}
	return node.Elements()[0]
}

func (p *Paper) nameLines(run []string) {
	if len(run) < 2 {
		return
	}
	numbers := []string{}
	for _, id := range run {
		cells, _ := p.tagParts(p.node(id))
		numbers = append(numbers, cells...)
	}
	if len(numbers) != 1 {
		return
	}
	for index, id := range run {
		p.eqLines[id] = equationLine{line: index + 1, of: len(run), number: numbers[0]}
	}
}
