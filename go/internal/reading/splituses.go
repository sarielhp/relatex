package reading

import "github.com/sarielhp/relatex/internal/evidence"

// splitUse is one printed use of a label whose number is partly text and partly math: its
// reference spans in print order (the block's text pieces and the pieces inside its formulas)
// and the block's formulas set wholly inside it.
type splitUse struct {
	pieces   []*Span
	formulas []*Span
	text     bool
}

// resolveSplitUses: \eqref{61} of {NLS$_a$} prints "NLS" as text and $_a$ as a formula, \ref of
// {($R_1$)} prints "(", $R_1$ and ")": the reference reads as spans of one use in the block and in
// the formulas inside it. The use resolves as one unit when its pieces, in print order, spell the
// label's number; its pieces then link the target and its formulas take the link. It returns the
// references it resolved, which the span-by-span pass leaves alone.
func (e *Evidence) resolveSplitUses(targets map[any]*Target) map[any]bool {
	inner := map[any][]*Span{}
	for _, entry := range e.mathReferences {
		inner[entry.Occurrence] = append(inner[entry.Occurrence], entry.Content...)
	}
	handled := map[any]bool{}
	for _, block := range e.blocks {
		uses, order := e.blockSplitUses(block, inner)
		for _, reference := range order {
			use := uses[reference]
			if splitCandidate(use) && e.resolveSplitUse(targets, use) {
				handled[reference] = true
			}
		}
	}
	return handled
}

// blockSplitUses gathers, by reference, the pieces of the uses a block prints.
func (e *Evidence) blockSplitUses(block *Block, inner map[any][]*Span) (map[any]*splitUse, []any) {
	uses := map[any]*splitUse{}
	order := []any{}
	use := func(reference any) *splitUse {
		if _, ok := uses[reference]; !ok {
			uses[reference] = &splitUse{}
			order = append(order, reference)
		}
		return uses[reference]
	}
	for _, span := range block.Content {
		switch span.Type {
		case "reference":
			current := use(span.Reference)
			current.pieces = append(current.pieces, span)
			current.text = true
		case "math":
			link, ok := e.enclosingLinks[span.Occurrence]
			if !ok {
				continue
			}
			current := use(link.reference)
			for _, piece := range inner[span.Occurrence] {
				if equalValues(piece.Reference, link.reference) {
					current.pieces = append(current.pieces, piece)
				}
			}
			current.formulas = append(current.formulas, span)
		}
	}
	return uses, order
}

// resolveSplitUse binds a split use whose joined pieces print the label's number exactly.
func (e *Evidence) resolveSplitUse(targets map[any]*Target, use *splitUse) bool {
	target := targets[use.pieces[0].Target]
	if target == nil {
		return false
	}
	for _, piece := range use.pieces {
		if !equalValues(piece.Target, use.pieces[0].Target) {
			return false
		}
	}
	// A number typeset as math is printed in pieces; a literal number keeps the span-by-span reading
	// (a \hyperref text around a formula, "$c$-packed") unless its text pieces alone spell it: a font
	// change within the number ({(\emph{a})} prints "(", "a", ")" in three faces).
	if len(use.formulas) > 0 && evidence.LiteralNumber(e.printedLabelNumber(target)) != nil {
		return false
	}
	expected := e.labelPrints(target)
	definition, _ := e.references.Get(use.pieces[0].Reference)
	raw := joinedText(use.pieces)
	printed := normalizePrinted(raw, true)
	selector := ""
	if definition != nil {
		selector = definition.Selector
	}
	if !linkedHyperrefText(selector, target, printed) && (expected == nil || !matchesPrintedUse(selector, raw, printed, *expected, true)) {
		return false
	}
	for _, piece := range use.pieces {
		piece.TargetBlock, piece.HasTargetBlock = target.Block, true
		if target.HasRow && truthy(target.Row) {
			piece.TargetRow, piece.HasTargetRow = target.Row, true
		}
	}
	for _, formula := range use.formulas {
		linkFormula(formula, use.pieces[0])
	}
	return true
}

// splitCandidate reports whether a use printed in pieces may name one number: a formula with text
// or several pieces (a math number, \tag text in several formulas), or several text pieces that
// may spell a literal number set in several faces.
func splitCandidate(use *splitUse) bool {
	if len(use.formulas) > 0 {
		return use.text || len(use.pieces) > 1
	}
	return len(use.pieces) > 1 && use.text
}

// markUses marks the spans of a use a block prints in several linked pieces (a font change, a
// formula between words, two formulas), which the page writes as one link.
func (e *Evidence) markUses() {
	for _, block := range e.blocks {
		pieces := map[any][]*Span{}
		for _, span := range block.Content {
			switch {
			case span.Type == "reference" && !unlinked(span):
				pieces[span.Reference] = append(pieces[span.Reference], span)
			case span.Type == "math" && span.Link != nil:
				if link, ok := e.enclosingLinks[span.Occurrence]; ok {
					pieces[link.reference] = append(pieces[link.reference], span)
				}
			}
		}
		for reference, spans := range pieces {
			for _, span := range spans {
				if len(spans) > 1 {
					span.Use = reference
				}
			}
		}
	}
}
