package bibclean

import (
	"fmt"
	"maps"
	"strings"
)

// expansionLimit bounds the macros one field expands: macros that each name the next one twice double the text with every step.
const expansionLimit = 2000

func (c *textCleaner) expandPreambleMacro(src string, start int, macro preambleMacro, pos *int) []textPiece {
	name := `\` + macro.name
	if !macro.expandable() {
		c.reasons = append(c.reasons, Reason{
			Kind:   "macro_with_args",
			Name:   name,
			Field:  c.field,
			Detail: fmt.Sprintf("@preamble macro %s takes an optional or delimited argument", name),
		})
		return []textPiece{{text: src[start:*pos], raw: true}}
	}
	if c.active[macro.name] {
		c.reasons = append(c.reasons, Reason{
			Kind:   "non_plain_macro",
			Name:   name,
			Field:  c.field,
			Detail: "recursive @preamble macro " + name,
		})
		return []textPiece{{text: src[start:*pos], raw: true}}
	}
	if c.env.expanded++; c.env.expanded > expansionLimit {
		c.reasons = append(c.reasons, Reason{Kind: "non_plain_macro", Name: name, Field: c.field, Detail: "the @preamble macros of the field expand too often"})
		return []textPiece{{text: src[start:*pos], raw: true}}
	}
	body, ok := macroBody(src, pos, macro)
	if !ok {
		c.reasons = append(c.reasons, Reason{
			Kind:   "macro_with_args",
			Name:   name,
			Field:  c.field,
			Detail: fmt.Sprintf("@preamble macro %s is missing a braced argument", name),
		})
		return []textPiece{{text: src[start:*pos], raw: true}}
	}
	nextActive := maps.Clone(c.active)
	nextActive[macro.name] = true
	sub := &textCleaner{env: c.env, field: c.field, verbatim: c.verbatim, active: nextActive, math: c.math}
	pieces := expandPreambleSub(sub, body)
	if macro.args == 0 && (c.verbatim || len(sub.reasons) > 0) {
		consumeCommandTrailer(src, pos)
	}
	if len(sub.reasons) > 0 {
		c.reasons = append(c.reasons, Reason{
			Kind:   "non_plain_macro",
			Name:   name,
			Field:  c.field,
			Detail: summarizeReasons(name, sub.reasons),
		})
		return []textPiece{{text: src[start:*pos], raw: true}}
	}
	return pieces
}

func expandPreambleSub(sub *textCleaner, body string) []textPiece {
	if sub.verbatim {
		return []textPiece{{text: sub.cleanVerbatim(body), raw: true}}
	}
	return sub.cleanSequence(body)
}

func summarizeReasons(macro string, reasons []Reason) string {
	parts := make([]string, 0, len(reasons))
	seen := map[string]bool{}
	for _, r := range reasons {
		item := r.Name
		if item == "" {
			item = r.Detail
		}
		if item != "" && !seen[item] {
			seen[item] = true
			parts = append(parts, item)
		}
	}
	if len(parts) == 0 {
		return fmt.Sprintf("@preamble macro %s is not plain text", macro)
	}
	return fmt.Sprintf("@preamble macro %s uses %s", macro, strings.Join(parts, ", "))
}
