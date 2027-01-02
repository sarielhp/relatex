package html

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/mathwidth"
	"github.com/sarielhp/relatex/internal/pagetree"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A row of an alignment that holds nothing but its tag, \tag*{Resolution rule (14)} before the first formula row, prints the label on a
// line of its own above the formula; the document has it in front of the formula of the next row (papers6/0519). The page keeps that line:
// beside the formula, the label pushed it aside from the other rows.
const labelLineCSS = `.display_math[data-label-line][data-label-line] { --beside: 0rem; --shift: 0rem; display: block !important; text-align: right !important; }` + "\n" +
	`.display_math[data-label-line][data-label-line] > [data-kind="text"] { display: inline; min-width: 0; }` + "\n" +
	`.display_math[data-label-line][data-label-line] > [data-kind="math"] { display: inline; width: auto; min-width: 0; }` + "\n" +
	`.display_math[data-label-line][data-label-line] > [data-kind="math"]:last-child { display: block !important; width: 100% !important; text-align: center; }` + "\n"

// labelLineLeftCSS puts the label at the start of its line where the class prints its numbers there.
const labelLineLeftCSS = `.display_math[data-label-line][data-label-line] { text-align: left !important; }` + "\n"

// labelLine is whether a display is a formula of an alignment behind a label that was printed on a line of its own: the display's first
// line holds exactly the glyphs of the spans before the formula, and a further line holds the rest.
func (p *Paper) labelLine(node *paperdoc.Node) bool {
	if node == nil || node.Type != "display_math" || !isAlignment(node.Semantics) {
		return false
	}
	content := p.contentWithoutFormulaPictures(node.Content)
	last := len(content) - 1
	if last < 1 || content[last].Type != "math" || content[last].Node == nil {
		return false
	}
	glyphs, ligated, known := p.labelGlyphs(content[:last])
	slots := firstLineSlots(node)
	return known && slots > 0 && (slots == glyphs || slots == glyphs-ligated)
}

func isAlignment(semantics *paperdoc.Semantics) bool {
	if semantics == nil || semantics.Environment == nil {
		return false
	}
	switch strings.TrimSuffix(*semantics.Environment, "*") {
	case "align", "alignat", "flalign":
		return true
	}
	return false
}

// firstLineSlots is the number of glyphs on the first of the printed lines of a display that has several, else 0.
func firstLineSlots(node *paperdoc.Node) int64 {
	provenance, _ := node.Extra["provenance"].(map[string]any)
	runs, _ := provenance["flow"].([]any)
	if len(runs) < 2 {
		return 0
	}
	run, _ := runs[0].([]any)
	if len(run) != 3 {
		return 0
	}
	first, hasFirst := run[1].(int64)
	last, hasLast := run[2].(int64)
	if !hasFirst || !hasLast {
		return 0
	}
	return last - first + 1
}

// textLigatures are the letters that a text font joins into one glyph ("quantification"), the longest first.
var textLigatures = strings.NewReplacer("ffi", "*", "ffl", "*", "ff", "*", "fi", "*", "fl", "*")

// labelGlyphs counts the characters that the spans of a label print, spaces aside, and how many fewer the glyphs are if its words are
// printed with ligatures (a font has all of them or none); unknown for a span that is neither words nor a formula,
// and for a label without a letter or a digit.
func (p *Paper) labelGlyphs(spans []*paperdoc.Span) (count, ligated int64, known bool) {
	var printed strings.Builder
	for _, span := range spans {
		switch {
		case span.LineBreak:
			return 0, 0, false
		case span.Type == "math" && span.Node != nil:
			formula := p.node(*span.Node)
			if formula == nil || formula.MathML == nil {
				return 0, 0, false
			}
			printed.WriteString(shownText(pagetree.Parse(*formula.MathML)))
		case (span.Type == "text" || span.Type == "reference") && span.Text != nil:
			printed.WriteString(*span.Text)
			ligated += int64(utf8.RuneCountInString(*span.Text) - utf8.RuneCountInString(textLigatures.Replace(*span.Text)))
		default:
			return 0, 0, false
		}
	}
	words := false
	for _, r := range printed.String() {
		if unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) {
			continue
		}
		words = words || unicode.IsLetter(r) || unicode.IsDigit(r)
		count++
	}
	return count, ligated, words
}

// shownText is the text a formula shows: that of its elements, without the TeX source that it carries.
func shownText(formula *pagetree.Node) string {
	if formula.Name == "annotation" {
		return ""
	}
	inner := mathwidth.Elements(formula)
	if len(inner) == 0 {
		return formula.TextContent()
	}
	var shown strings.Builder
	for _, element := range inner {
		shown.WriteString(shownText(element))
	}
	return shown.String()
}

// labelLineStyle is the style of the labels on lines of their own; none for a document that has no such label.
func (p *Paper) labelLineStyle() string {
	if p.doc == nil {
		return ""
	}
	for _, node := range p.doc.Nodes {
		if !p.labelLine(node) {
			continue
		}
		if geometry := p.doc.PageGeometry; geometry != nil && geometry.TagsLeft != nil && *geometry.TagsLeft {
			return labelLineCSS + labelLineLeftCSS
		}
		return labelLineCSS
	}
	return ""
}
