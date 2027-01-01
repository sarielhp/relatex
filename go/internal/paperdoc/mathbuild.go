package paperdoc

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/mathml"
)

func (b *builder) buildMathTyped(definitions map[int64][]string, occurrences []MathOccurrenceIn) {
	rows := map[string][]*mathRowIn{}
	for _, row := range b.reading.mathRows {
		rows[row.occurrence] = append(rows[row.occurrence], row)
	}
	references := map[string][]*spanIn{}
	for _, entry := range b.reading.mathReferences {
		references[entry.occurrence] = entry.content
	}
	seenReferences := map[any]bool{}
	formulas := map[string]int64{}
	for _, occurrence := range occurrences {
		formulas[occurrence.ID] = occurrence.Formula
	}
	unread := 0
	for _, occurrence := range occurrences {
		id, formulaID := occurrence.ID, occurrence.Formula
		if b.reading.nestedMath[id] || b.continued[id] {
			continue
		}
		payload := onePayload(definitions, formulaID)
		if continuation := b.continuations[id]; len(continuation) > 0 {
			payload = joinedMultline(definitions, formulas, payload, continuation)
			for _, row := range continuation {
				references[id] = append(references[id], references[row]...)
			}
		}
		children := b.storeMathRows(rows[id])
		formula := formulaMathML(payload, b.reading.taggedFormulas[strconv.FormatInt(formulaID, 10)], b.reading.mergedTags[strconv.FormatInt(formulaID, 10)])
		if b.displayed[id] && !strings.Contains(formula, "display=") {
			formula = strings.Replace(formula, "<math", "<math display=\"block\"", 1)
		}
		mapped := b.mappedMathML(mathml.Rewrite(formula))
		content := b.buildMathReferences(references[id], seenReferences)
		node := b.store(b.uid("math", id), "math", children, id)
		node.MathML, node.MathMLFormer, node.Tex = &mapped, formerMathML(formula), map[string]any{"status": "unavailable"}
		colors, complete := b.reading.mathColors.of(mapped, lineFormulas(formulaID, b.continuations[id], formulas))
		grounds, whole := b.reading.mathColors.groundsOf(mapped, lineFormulas(formulaID, b.continuations[id], formulas))
		node.MathColors, node.MathGrounds = colors, grounds
		if !complete || !whole {
			unread++
		}
		if len(content) > 0 {
			node.Content = content
		}
	}
	if unread > 0 {
		b.diagnostics.Add("math.color_unread", fmt.Sprintf("%d formulas have a part whose colour could not be read; that part is shown in the text's colour", unread),
			int64(unread))
	}
}

// storeMathRows makes nodes of the rows of a formula and returns their ids.
func (b *builder) storeMathRows(rows []*mathRowIn) []string {
	ids := []string{}
	for _, row := range rows {
		id := b.uid("row", row.id)
		node := b.store(id, "math_row", []string{}, row.id)
		node.Index, node.Tag, node.HasTag, node.MathMLPath = new(row.index), clonePtr(row.tag), true, new(row.mathmlPath)
		ids = append(ids, id)
	}
	return ids
}

// formerMathML is a formula in the form of earlier exports, "" when that is the form it has now or a glyph of it has
// no character.
func formerMathML(formula string) string {
	if former := mathml.RewriteAsBefore(formula); former != mathml.Rewrite(formula) && !strings.ContainsFunc(former, mathControl) {
		return former
	}
	return ""
}
