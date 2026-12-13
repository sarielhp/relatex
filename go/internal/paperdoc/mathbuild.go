package paperdoc

import (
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
		children := []string{}
		for _, row := range rows[id] {
			rowID := b.uid("row", row.id)
			node := b.store(rowID, "math_row", []string{}, row.id)
			node.Index, node.Tag, node.HasTag, node.MathMLPath = new(row.index), clonePtr(row.tag), true, new(row.mathmlPath)
			children = append(children, rowID)
		}
		formula := formulaMathML(payload, b.reading.taggedFormulas[strconv.FormatInt(formulaID, 10)], b.reading.mergedTags[strconv.FormatInt(formulaID, 10)])
		if b.displayed[id] && !strings.Contains(formula, "display=") {
			formula = strings.Replace(formula, "<math", "<math display=\"block\"", 1)
		}
		mapped := b.mappedMathML(mathml.CollapseOpenQuotes(mathml.UnescapeTextQuotes(mathml.LetterIdentifiers(mathml.DropBraceFill(mathml.CollapseHbar(formula))))))
		content := b.buildMathReferences(references[id], seenReferences)
		node := b.store(b.uid("math", id), "math", children, id)
		node.MathML, node.Tex = &mapped, map[string]any{"status": "unavailable"}
		if len(content) > 0 {
			node.Content = content
		}
	}
}
