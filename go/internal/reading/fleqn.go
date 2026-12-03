package reading

import (
	"regexp"
	"strings"
)

// tagFormula is the MathML of a display that holds only an equation's printed number.
var tagFormula = regexp.MustCompile(`\A<math[^>]*><mtext>([^<]*)</mtext></math>\z`)

// attachFlushLeftNumbers joins the number of a flush-left equation to its formula. With
// amsmath's fleqn, the display is one line box: the formula is an inline formula of its own,
// and the number reads as the display's whole math (an mtext). The inline formula becomes the
// display block, the number a text span after it, and the number's formula is consumed with
// it (like a formula nested in another's reading).
//
// When the number does not fit beside the formula, amsmath sets the two as rows of a display
// alignment (\emdf@Ra, \emdf@La): no display math list exists, and the number is a text paragraph
// of the equation's entity below (or, tags left, above) the formula's (fifth cohort 1354).
func (e *Evidence) attachFlushLeftNumbers() {
	tags := e.tagFormulas()
	equations := e.equationEntities()
	result := make([]*Block, 0, len(e.blocks))
	for _, block := range e.blocks {
		last := len(result) - 1
		paired := last >= 0 && e.sameCell(result[last], block) && equations[toS(block.Entity)]
		if paired && e.isMarkedEquationNumber(block) && flushLeftFormula(result[last], block) {
			displayFormula(result[last])
			join(result[last], block, false)
			continue
		}
		if paired && e.isMarkedEquationNumber(result[last]) && flushLeftFormula(block, result[last]) {
			displayFormula(block)
			join(block, result[last], true)
			result[last] = block
			continue
		}
		span, tag := numberSpan(block, tags)
		if span != nil && paired && flushLeftFormula(result[last], block) {
			formula := result[last]
			displayFormula(formula)
			formula.Content = append(withoutSpaces(formula), e.tagSpan(tag, span.Formula))
			for _, page := range block.Pages {
				formula.Pages = union(formula.Pages, page)
			}
			e.nestedMath = append(e.nestedMath, span.Occurrence)
			continue
		}
		result = append(result, block)
	}
	e.blocks = result
	e.promoteUnnumberedDisplays()
}

// equationEntities are the entities of the displays the source sets (equation, align, gather, ...):
// only there is a formula and a parenthesized text beside it an equation and its number. A table
// head that prints $T_{\rm rot}$(X) over (K) (aastex \colhead, papers5/1210) is no equation.
func (e *Evidence) equationEntities() map[string]bool {
	entities := map[string]bool{}
	for _, record := range e.input.Diagnostics {
		if record.Code == "equation_context" {
			entities[toS(record.Entity)] = true
		}
	}
	return entities
}

// sameCell: a formula and its number are set in one place, both in the same table cell or both
// outside any table. Neighbouring cells are no equation: a lone formula in a table cell beside a
// cell that prints "(11,55)" stays an inline formula (papers2/1182).
func (e *Evidence) sameCell(formula, number *Block) bool {
	return sameSpanOrigin(e.cellOf(formula), e.cellOf(number))
}

func sameSpanOrigin(a, b *SpanOrigin) bool {
	if a == nil || b == nil {
		return a == b
	}
	return sameOrigin(a, b) && a.ParagraphStart == b.ParagraphStart &&
		a.HasCaptionStart == b.HasCaptionStart && equalValues(a.CaptionStart, b.CaptionStart)
}

// cellOf is the table origin (table, copy, cell) of a block's first span set in a table, or nil.
func (e *Evidence) cellOf(block *Block) *SpanOrigin {
	for _, span := range block.Content {
		if origin, ok := e.origins[span]; ok {
			return origin
		}
	}
	return nil
}

// singleDisplays are the environments that set one formula as one display.
var singleDisplays = map[string]bool{"equation": true, "equation*": true, "displaymath": true}

// promoteUnnumberedDisplays: a flush-left display too wide for its line and given a tag that
// prints nothing (ntheorem's thmmarks end mark on an equation*) is set as a row of a display
// alignment like an equation whose number does not fit, with no number row: its formula is a
// prose block of the equation's entity, alone, and the display it is (the book 0003, 12 displays).
func (e *Evidence) promoteUnnumberedDisplays() {
	displays := map[string]bool{}
	for _, record := range e.input.Diagnostics {
		if record.Code == "equation_context" && record.Source == "latex-equation-hooks" && singleDisplays[record.Environment] {
			displays[toS(record.Entity)] = true
		}
	}
	for _, block := range e.blocks {
		if displays[toS(block.Entity)] && flushLeftFormula(block, block) {
			displayFormula(block)
		}
	}
}

// displayFormula makes a flush-left formula's paragraph its display block.
func displayFormula(formula *Block) {
	formula.Type = "display_math"
	for _, span := range formula.Content {
		if span.Type == "math" {
			span.Display = true
		}
	}
}

// tagFormulas are the formulas whose whole math is an equation tag, by formula id.
func (e *Evidence) tagFormulas() map[string]string {
	tags := map[string]string{}
	for _, record := range e.input.Maths {
		match := tagFormula.FindStringSubmatch(record.MathML)
		if match != nil && equationTag.MatchString(strings.TrimSpace(match[1])) {
			tags[toS(record.Formula)] = strings.TrimSpace(match[1])
		}
	}
	return tags
}

// numberSpan is the one math span of a display block whose formula is only a tag, and its tag.
func numberSpan(block *Block, tags map[string]string) (*Span, string) {
	if block.Type != "display_math" {
		return nil, ""
	}
	spans := withoutSpaces(block)
	if len(spans) != 1 {
		return nil, ""
	}
	span := spans[0]
	tag, ok := tags[toS(span.Formula)]
	if span.Type != "math" || !ok {
		return nil, ""
	}
	return span, tag
}

// flushLeftFormula: a prose block in the number's own entity that holds one inline formula and
// nothing else but spaces.
func flushLeftFormula(formula, number *Block) bool {
	if formula.Type != "paragraph" || formula.Entity == nil || !equalValues(formula.Entity, number.Entity) {
		return false
	}
	maths := 0
	for _, span := range formula.Content {
		switch {
		case span.Type == "math":
			maths++
		case span.Type == "text" && strings.TrimSpace(span.Text) == "":
		default:
			return false
		}
	}
	return maths == 1
}

func withoutSpaces(block *Block) []*Span {
	kept := make([]*Span, 0, len(block.Content))
	for _, span := range block.Content {
		if span.Type == "text" && strings.TrimSpace(span.Text) == "" {
			continue
		}
		kept = append(kept, span)
	}
	return kept
}

// tagSpan is an equation number printed beside its formula: a text span in the style its glyphs
// are set in (the collector's tag_style, \normalfont at the size around: a \small display's number
// is small); without that evidence, the document's body style (the most common style of its text).
func (e *Evidence) tagSpan(tag string, formula any) *Span {
	if style, known := e.tagStyles[toS(formula)]; known {
		return &Span{Type: "text", Text: " " + tag, HasText: true, Style: style}
	}
	counts := map[string]int{}
	styles := map[string]*StyleValue{}
	for _, block := range e.blocks {
		for _, span := range block.Content {
			if span.Type != "text" || span.Style == nil {
				continue
			}
			key := span.Style.key
			counts[key]++
			styles[key] = span.Style
		}
	}
	var best string
	for key, count := range counts {
		if count > counts[best] || (count == counts[best] && key < best) {
			best = key
		}
	}
	return &Span{Type: "text", Text: " " + tag, HasText: true, Style: styles[best]}
}
