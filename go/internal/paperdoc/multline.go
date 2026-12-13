package paperdoc

import (
	"strconv"

	"github.com/sarielhp/relatex/internal/mathml"
)

// readContinuations reads the multline displays the reading joined from several formulas
// (math_continuations): one display TeX set is one math node, whatever formulas recorded its lines.
func (b *builder) readContinuations() {
	b.continuations, b.continued = map[string][]string{}, map[string]bool{}
	for _, entry := range b.reading.continuations {
		b.continuations[entry.occurrence] = entry.rows
		for _, row := range entry.rows {
			b.continued[row] = true
		}
	}
}

// continues reports whether a span is a formula occurrence that continues a multline display: its
// lines belong to the display's first occurrence, so it adds no span and no node of its own.
func (b *builder) continues(span *spanIn) bool {
	return span.kind == "math" && b.continued[span.occurrence]
}

// onePayload is the one MathML a formula recorded (several differing payloads fail).
func onePayload(definitions map[int64][]string, formula int64) string {
	payloads, ok := definitions[formula]
	if !ok {
		lookupFail("key not found: " + strconv.FormatInt(formula, 10))
	}
	if len(payloads) != 1 {
		fail("Conflicting formula payloads")
	}
	return payloads[0]
}

// joinedMultline is the display's MathML: its first line's table with each continuing occurrence's
// rows appended (mathml.JoinMultline), or one eqnarray row of an IEEEeqnarray's cells
// (mathml.JoinEqnarrayCells, its continuations read in reading/cellrows.go).
func joinedMultline(definitions map[int64][]string, formulas map[string]int64, lead string, rows []string) string {
	parts := []string{lead}
	for _, row := range rows {
		formula, ok := formulas[row]
		if !ok {
			lookupFail("key not found: " + row)
		}
		parts = append(parts, onePayload(definitions, formula))
	}
	joined, ok := mathml.JoinMultline(parts)
	if !ok {
		joined, ok = mathml.JoinEqnarrayCells(parts)
	}
	if !ok {
		fail("Multline lines do not join into one table")
	}
	return joined
}

// formulaMathML is a formula's MathML with its equation tag split off; for a merged tag row
// (its mixed tag's glyphs carry no tag mark, books/0004 page 541) the tag's math stays in its
// label cell as merged tag math, as TeX set it as part of the row.
func formulaMathML(payload string, tagged, merged bool) string {
	formula, _ := mathml.SplitEquationTag(payload, tagged)
	if merged {
		formula = mathml.MergeMixedTagFormulas(formula)
	}
	return formula
}
