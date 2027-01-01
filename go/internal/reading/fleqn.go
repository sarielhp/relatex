package reading

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/xmltree"
)

// tagFormula is the MathML of a display that holds only an equation's printed number.
var tagFormula = regexp.MustCompile(`\A<math[^>]*><mtext(?: data-relatex-face="[^"]*")?>([^<]*)</mtext></math>\z`)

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
	e.attachQEDTagNumbers()
	e.attachBarredNumbers()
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
	e.attachTagOnlyRows()
	e.promoteUnnumberedDisplays()
}

// attachTagOnlyRows joins an alignment row that prints only its tag to the row before it. An empty
// align row carrying a word tag (\tag{\text{(by \Holder's ineq (55.4))}} on a row of its own,
// books/0004 page 541) sets no formula: TeX typesets only the tag, at the right in a line of its
// own. As a display of its own its MathML holds no formula but the tag's words, which no TeX
// formula holds; joined to the row above as text spans (and any reference spans printed inside
// the tag, books/0004 equation:holder:var), the tag prints with its row and the empty row's
// formula is consumed with it. An empty row printing only a bare number ((5)) keeps its display:
// the checker reads it as the row's number alone.
func (e *Evidence) attachTagOnlyRows() {
	result := make([]*Block, 0, len(e.blocks))
	for index, block := range e.blocks {
		var prev, next *Block
		if last := len(result) - 1; last >= 0 {
			prev = result[last]
		}
		if index+1 < len(e.blocks) {
			next = e.blocks[index+1]
		}
		// A tag mixing words with math sets no formula of its own either: it is
		// dismantled into its neighbouring row (dismantleMixedTagRow).
		if e.dismantleMixedTagRow(block, prev, next) {
			continue
		}
		if prev != nil && e.attachTagOnlyRow(prev, block) {
			continue
		}
		// A leading word tag row has no row above it in its alignment: it joins the row below.
		if next != nil && e.attachMixedTagRow(next, block, true) {
			continue
		}
		result = append(result, block)
	}
	e.blocks = result
}

func (e *Evidence) attachTagOnlyRow(prev, block *Block) bool {
	return e.attachMixedTagRow(prev, block, false)
}

// formula so cross-references inside a word tag stay linked spans on the host display block.
// Refuses to fold on missing or ambiguous substring matches, and never mutates input refs.
func (e *Evidence) tagRowSpans(tag string, span *Span) ([]*Span, bool) {
	refs := e.mathReferencesFor(span.Occurrence)
	if len(refs) == 0 {
		if spans, ok := e.tagGlyphSpans(tag, span.Formula); ok {
			return spans, true
		}
		return []*Span{e.tagSpan(tag, span.Formula)}, true
	}
	style := e.tagStyle(span.Formula)
	rest := tag
	spans := make([]*Span, 0, 2*len(refs)+2)
	for i, ref := range refs {
		if ref.Text == "" || strings.Count(rest, ref.Text) != countRemainingRefText(refs[i:], ref.Text) {
			return nil, false
		}
		idx := strings.Index(rest, ref.Text)
		if idx > 0 {
			spans = append(spans, &Span{Type: "text", Text: rest[:idx], HasText: true, Style: style})
		}
		cp := *ref
		if cp.Style == nil {
			cp.Style = style
		}
		spans = append(spans, &cp)
		rest = rest[idx+len(ref.Text):]
	}
	if rest != "" {
		spans = append(spans, &Span{Type: "text", Text: rest, HasText: true, Style: style})
	}
	if len(spans) > 0 && spans[0].Type == "text" {
		spans[0].Text = " " + spans[0].Text
	} else {
		spans = append([]*Span{{Type: "text", Text: " ", HasText: true, Style: style}}, spans...)
	}
	return spans, true
}

// tagGlyphSpans splits a folded tag's text at the style changes its glyphs
// carry (the collector's per-glyph tag_style on the tag formula's math
// items): a word tag set partly in italic (\tag*{(tesla \it Basic order
// trichotomy rule (17))} style mixed faces, papers6/0519) prints in those
// faces, never in the single style of its first glyph. Spaces carry no
// glyph item and take the style of the glyph before them. Refuses (so the
// caller keeps the one-span tag) unless every non-space character of the
// tag has exactly its glyph item.
func (e *Evidence) tagGlyphSpans(tag string, formula any) ([]*Span, bool) {
	styles := e.tagGlyphStyles(formula)
	glyphs := 0
	for _, r := range tag {
		if r != ' ' {
			glyphs++
		}
	}
	if styles == nil || len(styles) != glyphs {
		return nil, false
	}
	var spans []*Span
	at := -1
	for _, r := range tag {
		var style *StyleValue
		if r != ' ' {
			at++
			style = styles[at]
		} else if at >= 0 {
			style = styles[at]
		}
		if style == nil {
			return nil, false
		}
		if len(spans) == 0 || spans[len(spans)-1].Style != style {
			spans = append(spans, &Span{Type: "text", HasText: true, Style: style})
		}
		spans[len(spans)-1].Text += string(r)
	}
	if len(spans) == 0 {
		return nil, false
	}
	spans[0].Text = " " + spans[0].Text
	return spans, true
}

// tagGlyphStyles are the text styles of a formula's tag glyphs in position
// order (the collector's tag_style per math item), or nil when the formula
// has none.
func (e *Evidence) tagGlyphStyles(formula any) []*StyleValue {
	if e.textStyles == nil {
		return nil
	}
	type placed struct {
		position int64
		style    *StyleValue
	}
	var found []placed
	for _, record := range e.input.FlowCandidates {
		for _, item := range record.Items {
			if item.Type != "math" || !item.Tag || !item.HasTagStyle || !equalValues(item.Formula, formula) {
				continue
			}
			style := e.textStyles.values[item.TagStyle]
			if style == nil {
				return nil
			}
			found = append(found, placed{asInt(item.Position), style})
		}
	}
	if len(found) == 0 {
		return nil
	}
	slices.SortFunc(found, func(a, b placed) int {
		switch {
		case a.position < b.position:
			return -1
		case a.position > b.position:
			return 1
		}
		return 0
	})
	styles := make([]*StyleValue, len(found))
	for i, entry := range found {
		styles[i] = entry.style
	}
	return styles
}

func countRemainingRefText(refs []*Span, text string) int {
	count := 0
	for _, ref := range refs {
		if ref.Text == text {
			count++
		}
	}
	return count
}

func (e *Evidence) hasEnclosingLink(occurrence any) bool {
	for key := range e.enclosingLinks {
		if equalValues(key, occurrence) {
			return true
		}
	}
	return false
}

func (e *Evidence) mathReferencesFor(occurrence any) []*Span {
	var refs []*Span
	for _, entry := range e.mathReferences {
		if equalValues(entry.Occurrence, occurrence) {
			refs = append(refs, entry.Content...)
		}
	}
	return refs
}

func (e *Evidence) consumeTagRow(occurrence any) {
	e.nestedMath = append(e.nestedMath, occurrence)
	kept := e.mathReferences[:0]
	for _, entry := range e.mathReferences {
		if !equalValues(entry.Occurrence, occurrence) {
			kept = append(kept, entry)
		}
	}
	e.mathReferences = kept
}

// tagPart is one piece of a tag-only row's label cell, in print order: a word run (text)
// or an inner formula's printed text (math), the $\forall$ of \ctag{... $\forall$-...}.
type tagPart struct {
	text string
	math string
}

// tagOnlyRow is an alignment row that prints only its tag: a display block whose one formula is a
// single alignment row with a word tag in its label cell and nothing in its other cells. It
// returns the formula's span, the tag as printed, the alignment's class (align, gather,
// eqnarray, without a star) and, for a tag mixing words with math, its pieces in order.
func (e *Evidence) tagOnlyRow(block *Block) (*Span, string, string, []tagPart, bool) {
	if block.Type != "display_math" {
		return nil, "", "", nil, false
	}
	spans := withoutSpaces(block)
	if len(spans) != 1 || spans[0].Type != "math" {
		return nil, "", "", nil, false
	}
	class, tag, parts, ok := tagOnlyRowMathML(e.mathMLOf(spans[0].Formula))
	if !ok {
		return nil, "", "", nil, false
	}
	return spans[0], tag, class, parts, true
}

// tagOnlyRowMathML reads tagOnlyRow's shape from a formula's MathML. parts is nil for a
// word tag; a tag mixing words with an inner formula returns its label cell's pieces
// (tagParts); a tag of math alone is no tag-only row.
func tagOnlyRowMathML(source string) (string, string, []tagPart, bool) {
	if !strings.Contains(source, `intent=":equation-label"`) {
		return "", "", nil, false
	}
	table, class := alignTable(source)
	if table == nil {
		return "", "", nil, false
	}
	rows := table.Named("mtr")
	if len(rows) != 1 {
		return "", "", nil, false
	}
	cells := rows[0].Elements()
	if len(cells) < 2 || cells[0].Attrs["intent"] != ":equation-label" {
		return "", "", nil, false
	}
	tag := labelCellText(cells[0], false)
	if tag == "" || equationTag.MatchString(tag) {
		return "", "", nil, false
	}
	for _, cell := range cells[1:] {
		if strings.TrimSpace(cell.Content()) != "" {
			return "", "", nil, false
		}
	}
	parts, ok := tagParts(cells[0])
	return class, tag, parts, ok
}

// sameAlignRow: the block is one row of an alignment of the given class.
func (e *Evidence) sameAlignRow(block *Block, class string) bool {
	if block.Type != "display_math" {
		return false
	}
	spans := mathSpans(block)
	if len(spans) != 1 {
		return false
	}
	_, found := alignTable(e.mathMLOf(spans[0].Formula))
	return found == class
}

// alignTable is the single alignment table (<mtable class="align|gather|eqnarray[*]">) and its
// unstarred class, or (nil, "") when the formula is no alignment row.
func alignTable(source string) (*xmltree.Node, string) {
	if !strings.Contains(source, "<mtable") {
		return nil, ""
	}
	root, err := xmltree.Parse(source)
	if err != nil {
		return nil, ""
	}
	elements := root.Elements()
	if len(elements) != 1 || elements[0].Name != "mtable" {
		return nil, ""
	}
	class := strings.TrimSuffix(elements[0].Attrs["class"], "*")
	if class != "align" && class != "gather" && class != "eqnarray" {
		return nil, ""
	}
	return elements[0], class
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
// prose block of the equation's entity, alone, and the display it is (the book 0003, 12 displays). With ntheorem's amsmath option the
// number below such a display comes in one paragraph with it (books/0004, (45.2)).
func (e *Evidence) promoteUnnumberedDisplays() {
	displays := map[string]bool{}
	for _, record := range e.input.Diagnostics {
		if record.Code == "equation_context" && record.Source == "latex-equation-hooks" && singleDisplays[record.Environment] {
			displays[toS(record.Entity)] = true
		}
	}
	for _, block := range e.blocks {
		if displays[toS(block.Entity)] && (flushLeftFormula(block, block) || numberedFormula(block)) {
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

// numberedFormula is whether a paragraph is one formula and a number behind or before it, and nothing else.
func numberedFormula(block *Block) bool {
	formula, number := *block, *block
	formula.Content, number.Content = nil, nil
	for _, span := range block.Content {
		if span.Type == "math" {
			formula.Content = append(formula.Content, span)
		} else {
			number.Content = append(number.Content, span)
		}
	}
	return flushLeftFormula(&formula, block) && isEquationNumber(&number)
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
	return &Span{Type: "text", Text: " " + tag, HasText: true, Style: e.tagStyle(formula)}
}

func (e *Evidence) tagStyle(formula any) *StyleValue {
	if style, known := e.tagStyles[toS(formula)]; known {
		return style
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
	return styles[best]
}
