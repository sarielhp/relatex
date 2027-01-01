package paperdoc

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
)

func (b *builder) degradeInvisibleMath(math MathRetentionIn) bool {
	for _, row := range math.Diagnostics {
		if row.Code != "math_without_visible_nodes" {
			return false
		}
	}
	for _, row := range math.Diagnostics {
		b.diagnostics.Add("math.nothing_visible", fmt.Sprintf("%d formulas have no visible nodes to verify; they print from their MathML (%s)",
			len(row.Formulas), formulaList(row.Formulas)), nil)
	}
	return true
}

func formulaList(formulas []any) string {
	parts := make([]string, len(formulas))
	for index, formula := range formulas {
		parts[index] = toS(formula)
	}
	return strings.Join(parts, ", ")
}

func (b *builder) verifyRetentionTyped(math MathRetentionIn) {
	rows := b.reading.diagnostics
	reading := b.reading.verified
	if !reading {
		reading = true
		for _, row := range rows {
			_, known := degradable[row.Code]
			reading = reading && known
		}
	}
	mathOK := b.degradeInvisibleMath(math) && math.Status == "verified"
	if !reading || !mathOK {
		all := make([]any, 0, len(rows)+len(math.RawDiags))
		for _, row := range rows {
			all = append(all, map[string]any{"code": row.Code})
		}
		bytes, _ := canonjson.Marshal(append(all, math.RawDiags...))
		fail("Paper retention unresolved: %s", bytes)
	}
	if !b.reading.notesVerified {
		detail, _ := canonjson.Marshal(b.reading.notesDetail)
		fail("Paper reading notes must verify before export: %s", detail)
	}
	for _, row := range b.declareUncheckedDrawings(rows) {
		if !plainTableRule(row, rows) {
			b.degrade(row)
		}
	}
}

func plainTableRule(row DegradationRow, rows []DegradationRow) bool {
	if (row.Code != "unsupported_reading_node" && row.Code != "unclassified_running_rule") || row.Table == nil {
		return false
	}
	for _, other := range rows {
		if other.Code != "unsupported_table_layout" {
			continue
		}
		if other.Table == nil || canonjson.Equal(other.Table, row.Table) {
			return true
		}
	}
	return false
}

func (b *builder) degrade(row DegradationRow) {
	message, location := degradation(row)
	code := degradable[row.Code]
	if code == "" {
		lookupFail(fmt.Sprintf("key not found: %q", row.Code))
	}
	referenced := func() bool {
		return slices.ContainsFunc(b.referencedLabels(), func(label any) bool { return canonjson.Equal(label, row.Label) })
	}
	switch {
	case code == "label.unresolved_owner" && row.Marker != nil && (row.FrontMark || referenced()):
		code = "label.unowned_marker"
	case code == "label.unresolved_owner" && !referenced():
		code = "label.unowned_unreferenced"
	}
	b.diagnostics.Add(code, message, nil, location...)
}

func (b *builder) referencedLabels() []any {
	if b.labelsReady {
		return b.referenced
	}
	spans := []*spanIn{}
	for _, block := range b.allBlocks() {
		spans = append(spans, block.content...)
	}
	for _, entry := range b.reading.mathReferences {
		spans = append(spans, entry.content...)
	}
	b.referenced = []any{}
	for _, span := range deepInput(spans) {
		if span.kind == "reference" {
			b.referenced = append(b.referenced, optionalValue(span.target))
		}
	}
	b.labelsReady = true
	return b.referenced
}
