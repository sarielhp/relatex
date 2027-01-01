package reading

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/fold"
	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// mathRows is MathRows: row identities are occurrence-scoped paths into retained,
// unmodified MathML.
type mathRows struct {
	math    map[any]MathRecord
	classes map[any]string
	rows    []*MathRow
	// formulas: the print tree's formula places; a gather is read row by row where the tree sets its formula as a
	// row of a gather display (without the tree it is not).
	formulas areas.Formulas
	// mergedTagRows: the formulas whose mixed tag TeX set as part of the row (noteMergedTagRow):
	// their finished MathML splices the tag's math into the label cell, so their row tags read
	// as the cell's mtext alone there (labelCellText).
	mergedTagRows map[string]int64
}

func newMathRows(records []MathRecord, occurrences []RetentionOccurrence, formulas areas.Formulas, mergedTagRows map[string]int64) (*mathRows, error) {
	m := &mathRows{math: map[any]MathRecord{}, classes: map[any]string{}, formulas: formulas, mergedTagRows: mergedTagRows}
	for _, record := range records {
		m.math[record.Formula] = record
	}
	m.rows = []*MathRow{}
	for _, occurrence := range occurrences {
		rows, err := m.rowsFor(occurrence)
		if err != nil {
			return nil, err
		}
		m.rows = append(m.rows, rows...)
	}
	return m, nil
}

// target is MathRows#target: the row id a label names inside block (nil when it names the whole
// formula); ok is false when the label's row cannot be matched.
func (m *mathRows) target(label *LabelRecord, block *Block) (any, bool, error) {
	environment := label.MathEnvironment
	if environment == "" || environment == "equation" || environment == "equation*" {
		return nil, true, nil
	}
	if !slices.Contains([]string{"align", "align*", "gather", "gather*", "eqnarray", "eqnarray*"}, environment) || !truthy(label.MathRow) {
		return nil, false, nil
	}
	class, known := m.classes[label.Formula]
	if !known || class != strings.TrimSuffix(environment, "*") {
		return nil, false, nil
	}
	var occurrence any
	found := false
	for _, span := range block.Content {
		if equalValues(span.Formula, label.Formula) {
			occurrence, found = span.Occurrence, true
			break
		}
	}
	if !found {
		return nil, false, failure("undefined method 'fetch' for nil")
	}
	var row *MathRow
	for _, item := range m.rows {
		if equalValues(item.Occurrence, occurrence) && equalValues(item.Index, label.MathRow) {
			row = item
			break
		}
	}
	number := referenceNumber(label.Number)
	// A number the source reading cannot spell (\frac in a tag) is matched by what the collector
	// saw it print.
	if printed, ok := label.Printed.Number(); ok && number == nil {
		number = &printed
	}
	if row == nil || number == nil {
		return nil, false, nil
	}
	// LuaMML drops a hyphen from a tag's text (\tag{I-RI1} reads (IRI1)): compare without hyphens.
	tag := fold.PlainTag(toS(row.Tag))
	if fold.PlainTag(*number) != tag && fold.PlainTag("("+*number+")") != tag {
		return nil, false, nil
	}
	return row.ID, true, nil
}

func (m *mathRows) rowsFor(occurrence RetentionOccurrence) ([]*MathRow, error) {
	formula := occurrence.Formula
	record, ok := m.math[formula]
	if !ok {
		return nil, missingIdentity(formula)
	}
	root, err := xmltree.Parse(record.MathML)
	if err != nil {
		return nil, failure("%v", err)
	}
	elements := root.Elements()
	if len(elements) != 1 {
		return nil, nil
	}
	table := elements[0]
	family := strings.TrimSuffix(table.Attrs["class"], "*")
	if table.Name != "mtable" || (family != "align" && family != "gather" && family != "eqnarray") {
		return nil, nil
	}
	if family == "gather" && !m.gatherRow(formula) {
		return nil, nil
	}
	m.classes[formula] = family
	result := []*MathRow{}
	for index, row := range table.Named("mtr") {
		cells := row.Elements()
		if len(cells) == 0 {
			return nil, failure("undefined method 'attributes' for nil")
		}
		tag := cells[0]
		// The row's tag is its label cell's text, as printed and as the document validation reads it:
		// math in a tag keeps its minus signs (\tag{use $c_{1-s}$}, second cohort 511). A label
		// matches it without hyphens or minus signs (plainTag).
		var text any
		if tag.Attrs["intent"] == ":equation-label" {
			_, merged := m.mergedTagRows[toS(formula)]
			text = labelCellText(tag, merged)
		}
		id := occurrence.ID
		result = append(result, &MathRow{
			ID: fmt.Sprintf("%s.r%d", toS(id), index+1), Occurrence: id, Formula: formula,
			Index: int64(index + 1), MathMLPath: fmt.Sprintf("/math/mtable/mtr[%d]", index+1), Tag: text,
		})
	}
	return result, nil
}

// labelCellText is the text of a row's label cell: its mtext children and the glyphs of the
// formulas its tag typesets (mrow class="tag-formula", tex/relatex-external-equations.lua), joined
// and stripped; a no-break space at a run's edge (MathML trims token edges) reads as a space.
// For a merged tag row (merged: no glyph of the row is tag-marked, noteMergedTagRow) whose
// tag mixes words with math, the finished MathML splices that math into the cell without its
// tag formula, and the label text reads as the cell's mtext alone: that is the label text the
// document validation reads there (lib/relatex/document.rb label_text: mtext children and
// tag-formula glyphs; spliced math is direct cell math, not read, like luamml's own tags).
// The math stays in the cell's MathML as printed; only this redundant row-tag text, which no
// label names for a word tag, reads mtext-only.
func labelCellText(cell *xmltree.Node, merged bool) string {
	// A merged row's tag formula is spliced into the cell only when the tag mixes words with
	// math (MergeMixedTagFormulas, the same direct-mtext-letters reading); a tag of math alone
	// keeps it, and its glyphs stay here.
	words := false
	for _, child := range cell.Elements() {
		if child.Name == "mtext" {
			for _, r := range child.Content() {
				if unicode.IsLetter(r) {
					words = true
				}
			}
		}
	}
	var builder strings.Builder
	for _, child := range cell.Elements() {
		if child.Name == "mtext" || (!(merged && words) && child.Name == "mrow" && child.Attrs["class"] == mathml.TagFormulaClass) {
			builder.WriteString(child.Content())
		}
	}
	return stripSpace(strings.ReplaceAll(builder.String(), "\u00a0", " "))
}

// gatherRow: the print tree sets the formula as a row of a gather display (a formula holding the display's lines).
func (m *mathRows) gatherRow(formula any) bool {
	if m.formulas == nil {
		return false
	}
	place, ok := m.formulas.Place(asInt(formula))
	return ok && (place.Environment == "gather" || place.Environment == "gather*") && len(place.Lines) > 0
}
