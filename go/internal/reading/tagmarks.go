package reading

import (
	"sort"
	"strings"
)

// The collector marks the material a display's tag sets (tag: true on its flow items: amsmath's
// \maketag@@@, the kernel's \@eqnnum; approved 2026-11-10). The reader records which text spans and
// formulas came from marked items, and knows an equation's number by that mark; the shape rule
// (isEquationNumber: a paragraph printing "(number)") stays the fallback where nothing is marked.
const (
	tagMarked   = 1
	tagUnmarked = 2
)

// markTagSpan records whether the item merged into (or opening) a text span was tag material.
func (e *Evidence) markTagSpan(span *Span, item *FlowItem) {
	if e.tagSpans == nil {
		e.tagSpans = map[*Span]int{}
	}
	state := tagUnmarked
	if item.Tag {
		state = tagMarked
	}
	e.tagSpans[span] |= state
}

// taggedFormulaSet: the formulas inside which TeX set a display tag (an equation number or \tag:
// glyphs of a math item the collector marked tag). A fleqn display carries its number inside its
// formula; a formula without such a record owns no number, whatever it ends with (papers5/1229).
func (e *Evidence) taggedFormulaSet() map[string]int64 {
	if e.taggedFormulas != nil {
		return e.taggedFormulas
	}
	e.taggedFormulas = map[string]int64{}
	for _, record := range e.input.FlowCandidates {
		for _, item := range record.Items {
			if item.Type == "math" && item.Tag && item.Formula != nil && positive(item.Formula) {
				e.taggedFormulas[toS(item.Formula)] = asInt(item.Formula)
			}
		}
	}
	return e.taggedFormulas
}

// mergedTagRowList is mergedTagRows in formula-id order, for the reading's result.
func (e *Evidence) mergedTagRowList() []any {
	return sortedFormulaIDs(e.mergedTagRows)
}

func sortedFormulaIDs(formulas map[string]int64) []any {
	keys := make([]string, 0, len(formulas))
	for key := range formulas {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	list := make([]any, 0, len(keys))
	for _, key := range keys {
		list = append(list, formulas[key])
	}
	return list
}

// taggedFormulaList is taggedFormulaSet in formula-id order, for the reading's result.
func (e *Evidence) taggedFormulaList() []any {
	return sortedFormulaIDs(e.taggedFormulaSet())
}

// markTagFormula records a formula read from marked items (the math of \tag{$A$}).
func (e *Evidence) markTagFormula(item *FlowItem) {
	if !item.Tag {
		return
	}
	if e.tagMath == nil {
		e.tagMath = map[string]bool{}
	}
	e.tagMath[toS(item.Formula)] = true
	e.noteTagStyle(item)
}

// noteTagStyle records the text style of a formula's first tag glyph that names one (tag_style:
// the font \maketag@@@ sets the number in, a declared text font).
func (e *Evidence) noteTagStyle(item *FlowItem) {
	if !item.HasTagStyle || e.textStyles == nil || e.textStyles.values[item.TagStyle] == nil {
		return
	}
	if e.tagStyles == nil {
		e.tagStyles = map[string]*StyleValue{}
	}
	key := toS(item.Formula)
	if _, seen := e.tagStyles[key]; !seen {
		e.tagStyles[key] = e.textStyles.values[item.TagStyle]
	}
}

// spanTag is a span's mark: tagMarked, tagUnmarked, or 0 for a span that says nothing (white space,
// a span of another kind).
func (e *Evidence) spanTag(span *Span) int {
	switch span.Type {
	case "text":
		if strings.TrimSpace(span.Text) == "" {
			return 0
		}
		return e.tagSpans[span]
	case "math":
		if e.tagMath[toS(span.Formula)] {
			return tagMarked
		}
		return tagUnmarked
	}
	return tagUnmarked
}

// markedTag: whether the spans carry the mark at all (decided), and whether every one that says
// anything is tag material (marked).
func (e *Evidence) markedTag(spans []*Span) (marked, decided bool) {
	all, anyMarked := true, false
	for _, span := range spans {
		switch e.spanTag(span) {
		case tagMarked:
			anyMarked = true
		case 0:
		default:
			all = false
		}
	}
	return anyMarked && all, anyMarked
}

// isMarkedEquationNumber is isEquationNumber by the collector's mark: a paragraph of the equation's
// entity holding only tag material. Without any mark, the shape rule decides.
func (e *Evidence) isMarkedEquationNumber(block *Block) bool {
	marked, decided := e.markedTag(block.Content)
	if !decided {
		return isEquationNumber(block)
	}
	return marked && block.Type == "paragraph" && block.Entity != nil
}
