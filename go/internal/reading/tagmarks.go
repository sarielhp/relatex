package reading

import (
	"slices"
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

// attachBarredNumbers gives an equation the number that stands in one paragraph with a bar of the box around it: \hbox{\vrule\vbox{…}\vrule}
// sets the bars and the lines of its box in one row (the table of displays of amsldoc, books/0001). The bar stays where it is.
func (e *Evidence) attachBarredNumbers() {
	for index, block := range e.blocks {
		if block.Type != "paragraph" {
			continue
		}
		bars := 0
		for bars < len(block.Content) && block.Content[bars].Type == "rule" {
			bars++
		}
		if bars > 0 && index+1 < len(e.blocks) && e.givesNumber(block, e.blocks[index+1], block.Content[bars:], true) {
			block.Content = block.Content[:bars:bars]
			continue
		}
		bars = len(block.Content)
		for bars > 0 && block.Content[bars-1].Type == "rule" {
			bars--
		}
		if bars < len(block.Content) && index > 0 && e.givesNumber(block, e.blocks[index-1], block.Content[:bars], false) {
			block.Content = slices.Clone(block.Content[bars:])
		}
	}
}

// givesNumber moves the spans of a block to the display beside it when the collector marked all of them as its tag.
func (e *Evidence) givesNumber(block, display *Block, spans []*Span, before bool) bool {
	if marked, _ := e.markedTag(spans); !marked || !numbers(display, block) {
		return false
	}
	join(display, &Block{Content: spans, Pages: block.Pages}, before)
	return true
}

// attachQEDTagNumbers splits an equation's tag from a proof's QED mark when TeX set both in one
// paragraph of the display's entity (amsmath loaded before amsthm):
//   - after a display, [tag, qed] moves the tag onto the display and keeps [qed] after it;
//   - before a display (leqno), [qed, tag] moves the tag before the display and [qed] after it.
//
// A trailing [qed, tag] (amsthm loaded before amsmath, printed together on one line) stays intact.
func (e *Evidence) attachQEDTagNumbers() {
	result := make([]*Block, 0, len(e.blocks))
	for index := 0; index < len(e.blocks); index++ {
		block := e.blocks[index]
		if last := len(result) - 1; last >= 0 && numbers(result[last], block) {
			if tag, qed, ok := e.splitTagAndQED(block.Content, true); ok {
				e.moveTagSlots(block, result[last])
				join(result[last], &Block{Content: tag, Pages: block.Pages}, false)
				block.Content = qed
				result = append(result, block)
				continue
			}
		}
		if index+1 < len(e.blocks) && numbers(e.blocks[index+1], block) {
			if tag, qed, ok := e.splitTagAndQED(block.Content, false); ok {
				display := e.blocks[index+1]
				e.moveTagSlots(block, display)
				join(display, &Block{Content: tag, Pages: block.Pages}, true)
				block.Content = qed
				result = append(result, display, block)
				index++
				continue
			}
		}
		result = append(result, block)
	}
	e.blocks = result
}

func isQEDSymbolSpan(span *Span) bool {
	return span.Type == "symbol" && (equalValues(span.Name, "qed_open_square") || equalValues(span.Name, "qed"))
}

// splitTagAndQED separates a sole QED symbol from tag-marked spans in a paragraph:
// when tagFirst is true it matches [tag..., space?, qed]; otherwise [qed, space?, tag...].
func (e *Evidence) splitTagAndQED(spans []*Span, tagFirst bool) (tag, qed []*Span, ok bool) {
	qedAt := -1
	for i, span := range spans {
		if !isQEDSymbolSpan(span) {
			continue
		}
		if qedAt >= 0 {
			return nil, nil, false
		}
		qedAt = i
	}
	if qedAt < 0 {
		return nil, nil, false
	}
	rest := spans[qedAt+1:]
	tag = spans[:qedAt]
	if !tagFirst {
		tag, rest = rest, tag
	}
	if !onlyBlankSpans(rest) {
		return nil, nil, false
	}
	tag = trimBlankSpans(tag)
	if marked, decided := e.markedTag(tag); !decided || !marked {
		return nil, nil, false
	}
	return tag, []*Span{spans[qedAt]}, true
}

func isBlankSpan(span *Span) bool {
	return span.Type == "text" && strings.TrimSpace(span.Text) == ""
}

func onlyBlankSpans(spans []*Span) bool {
	for _, span := range spans {
		if !isBlankSpan(span) {
			return false
		}
	}
	return true
}

func trimBlankSpans(spans []*Span) []*Span {
	for len(spans) > 0 && isBlankSpan(spans[0]) {
		spans = spans[1:]
	}
	for len(spans) > 0 && isBlankSpan(spans[len(spans)-1]) {
		spans = spans[:len(spans)-1]
	}
	return spans
}

// moveTagSlots rebinds tag-marked flow item slots from a split QED paragraph to its display block
// so glyph ownership and native PDF checks follow the moved equation number.
func (e *Evidence) moveTagSlots(from, to *Block) {
	if e.owners == nil {
		return
	}
	for key, holder := range e.slotBlocks {
		if holder != from {
			continue
		}
		row, found := e.owners.Get(key.Owner)
		if !found || key.Slot < 1 || int(key.Slot) > len(row.Items) {
			continue
		}
		if row.Items[key.Slot-1].Tag {
			e.slotBlocks[key] = to
		}
	}
}
