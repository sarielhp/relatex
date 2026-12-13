package reading

import (
	"strings"

	"github.com/sarielhp/relatex/internal/evidence"
)

// printsTag: the display prints "(number)": as its trailing text span, or in a row's label cell
// of one of its formulas.
func (e *Evidence) printsTag(block *Block, number string) bool {
	tag := "(" + number + ")"
	if len(taggedDisplays([]*Block{block}, number)) == 1 || e.printsMathDisplayTag(block, number) {
		return true
	}
	for _, span := range block.Content {
		if span.Type == "math" && e.formulaPrintsTag(span.Formula, tag) {
			return true
		}
	}
	return false
}

// printingDisplays are the displays that print "(number)" (printsTag).
func (e *Evidence) printingDisplays(displays []*Block, number string) []*Block {
	if number == "" {
		return nil
	}
	printing := []*Block{}
	for _, display := range displays {
		if e.printsTag(display, number) {
			printing = append(printing, display)
		}
	}
	return printing
}

// enclosingMatchesStarredRow: whether the enclosing target blocks resolved for a starred-alignment
// row label accept it: a heading (numbered or starred, papers/0060), or a numbered element opening
// with the label's number ("4.2 Induction step", "Lemma 26.", papers4/1042). An unnumbered proof
// (books/0004 equation:m:k, "Proof: ...") returns false so the label keeps targeting its display.
func enclosingMatchesStarredRow(label *LabelRecord, blocks []*Block) bool {
	if len(blocks) == 0 {
		return false
	}
	for _, block := range blocks {
		if block.Type == "heading" || block.Type == "section" || titleSpans(block) > 0 {
			return true
		}
	}
	return label.Number != "" && printsNumber(blocks, label.Number)
}

// starredRowWithoutTag: a label in a starred alignment's own row that prints no tag
// (align* with \label but no \tag, books/0004 equation:m:k) names the whole display:
// matching the row by its tag fails because the row's label cell is empty, the label's
// number being the enclosing counter's (proof 39), not a tag. A row printing another
// tag keeps the unresolved row target.
func (e *Evidence) starredRowWithoutTag(label *LabelRecord, block *Block) bool {
	if e.mathRows == nil || !strings.HasSuffix(label.MathEnvironment, "*") || !truthy(label.MathRow) {
		return false
	}
	var occurrence any
	found := false
	for _, span := range block.Content {
		if span.Type == "math" && equalValues(span.Formula, label.Formula) {
			occurrence, found = span.Occurrence, true
			break
		}
	}
	if !found {
		return false
	}
	for _, row := range e.mathRows.rows {
		if equalValues(row.Occurrence, occurrence) && equalValues(row.Index, label.MathRow) {
			return stripSpace(toS(row.Tag)) == ""
		}
	}
	return false
}

// mathMLOf is a formula's recorded MathML, empty when none was recorded.
func (e *Evidence) mathMLOf(formula any) string {
	if e.formulaMathML == nil {
		e.formulaMathML = map[any]string{}
		for _, record := range e.input.Maths {
			e.formulaMathML[record.Formula] = record.MathML
		}
	}
	return e.formulaMathML[formula]
}

// continuedFormulaBlocks: one display set as several formulas (a multline broken over two
// displays, fourth cohort 961) records its label on the first formula, while its number is
// printed by the last part. When the formula's own display prints no number, the label names
// the one display of the same equation that prints it. A row label (an align row's) names a row
// of its own formula, which no other display holds: it keeps its display (second cohort 268,
// whose recorded row prints no number while the row before it prints the label's).
func (e *Evidence) continuedFormulaBlocks(label *LabelRecord, blocks []*Block) []*Block {
	number := evidence.LiteralNumber(label.Number)
	if len(blocks) != 1 || truthy(label.MathRow) || number == nil || *number == "" || blocks[0].Type != "display_math" ||
		e.printsTag(blocks[0], *number) {
		return blocks
	}
	entity := blocks[0].Entity
	printing := e.blocksWhere(func(block *Block) bool {
		return block.Type == "display_math" && equalValues(block.Entity, entity) &&
			e.printsTag(block, *number)
	})
	if len(printing) == 1 {
		return printing
	}
	return blocks
}

// unprintedDisplayTagBlocks: an equation whose number no display prints, but a line of its own
// does (a stray \\ at the end of an equation sets an empty row that carries the label's number,
// fourth cohort 1065): the label names that line.
func (e *Evidence) unprintedDisplayTagBlocks(label *LabelRecord, displays, blocks []*Block) []*Block {
	number := evidence.LiteralNumber(label.Number)
	if number == nil || *number == "" {
		return nil
	}
	for _, display := range displays {
		if e.printsTag(display, *number) {
			return nil
		}
	}
	return one(tagBlocks(blocks, label))
}

// displayTagLabel: a \tag in a starred display (equation*, or \[ under amsmath) prints the
// label's number without stepping the equation counter, so the label records the last counter
// stepped (its section) and that section's heading as its target. When the label sits in the
// display's own context, carries amsmath's tag anchor (AMS.n) or prints its tag in a block of
// the display (without hyperref), and the heading does not print its number, it names the
// display (papers5/1350 eq:indhyp, papers4/1172 61). A label of an untagged
// starred display keeps its section, whose heading prints the number it records.
//
// The one non-starred shape: a label in an IEEEeqnarray cell row (papers6/0519 eq0rr1+ in
// TABLE XXII) records the counter in force around the alignment (its float's table) with
// hyperref's equation anchor, while its row display prints its number. Only when a cell-row
// display of its entity prints that number (cellrows.go) does it name that display; an
// equation anchor alone never converts a label.
func (e *Evidence) displayTagLabel(label *LabelRecord) *LabelRecord {
	entity := label.Entity
	target := label.TargetEntity
	cellRow := strings.HasPrefix(label.Anchor, "equation.") &&
		e.cellRowPrintsTag(entity, printedLabelNumber(label))
	if truthy(label.Formula) || label.Counter == "equation" || !positive(entity) || equalValues(entity, target) ||
		(!e.starredDisplayContext(entity) && !cellRow) {
		return label
	}
	number := label.Number
	// Without hyperref no anchor marks the tag: a block of the display prints it instead.
	if !strings.HasPrefix(label.Anchor, "AMS.") && !e.entityPrintsTag(entity, number) {
		return label
	}
	printing := e.blocksWhere(func(block *Block) bool {
		return equalValues(block.Entity, target) && printedNumber(leadingText(block), number)
	})
	if number == "" || len(printing) > 0 {
		return label
	}
	cp := *label
	cp.Counter = "equation"
	cp.TargetEntity = entity
	return &cp
}

// starredDisplayContext: the context is a starred display's (an equation_context of equation*,
// align*, ...), which steps no equation counter.
func (e *Evidence) starredDisplayContext(entity any) bool {
	for _, record := range e.input.Diagnostics {
		if record.Code == "equation_context" && record.Source == "latex-equation-hooks" &&
			equalValues(record.Entity, entity) && strings.HasSuffix(record.Environment, "*") {
			return true
		}
	}
	return false
}
