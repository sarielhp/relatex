package papersource

import (
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/sarielhp/relatex/internal/notes"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// tagPlan is the print sequence of a block holding a dismantled mixed tag (the reading's
// dismantleMixedTagRow): the folded text of its text spans and tag-formula math children
// in content order. The tag's words and its inner formulas are glyphs of one display
// conversion, so the trace cannot tell them apart; a glyph binds to an inner formula's
// node only at the position the formula prints in this sequence, never by its text alone
// (the "x" of "max" is no $x$).
type tagPlan struct {
	runes  []rune
	owners []string // per rune: the math child printing it, "" for a word
	used   []bool
	cursor int
	last   string // owner of the last claimed position
	// formulas are the tag rows' display formulas: only their glyphs claim positions.
	formulas map[int64]bool
}

// descentText folds a glyph's text and a math child's printed text to the forms the plan
// compares: compatibility-folded, without spaces (a macron accent glyph folds to a space
// with its combining mark, the MathML text carries the mark alone), and with the modifier
// tilde read as the tilde glyph TeX prints.
func descentText(text string) string {
	var builder strings.Builder
	for _, r := range norm.NFKC.String(text) {
		if unicode.IsSpace(r) {
			continue
		}
		if r == '˜' {
			r = '~'
		}
		builder.WriteRune(r)
	}
	return builder.String()
}

// addTagPlans builds the plan of every block whose content holds a dismantled tag's inner
// formula (a math child whose occurrence is the reading's synthetic tag occurrence).
func (o *ownerIndex) addTagPlans(document *paperdoc.Document) {
	if document == nil {
		return
	}
	for id, node := range document.Nodes {
		if node == nil || !holdsTagFormula(document, node) {
			continue
		}
		plan := &tagPlan{formulas: map[int64]bool{}}
		for _, span := range node.Content {
			switch {
			case span.Type == "text" && span.Text != nil:
				plan.add(descentText(*span.Text), "")
			case span.Type == "math" && span.Node != nil && isTagFormula(document.Nodes[*span.Node]):
				child := document.Nodes[*span.Node]
				plan.add(descentText(notes.MathMLText(*child.MathML)), *span.Node)
				if row, ok := tagRowFormula(child.Provenance.InspectionKey); ok {
					plan.formulas[row] = true
				}
			}
		}
		plan.used = make([]bool, len(plan.runes))
		o.tagPlans[id] = plan
	}
}

// isTagFormula: a math node of a dismantled tag's inner formula, whose glyphs shipped inside
// the tag row's display conversion, under that row's formula and never under their own.
func isTagFormula(child *paperdoc.Node) bool {
	return child != nil && child.Type == "math" && child.MathML != nil && strings.HasPrefix(child.Provenance.InspectionKey, "tagf-")
}

func holdsTagFormula(document *paperdoc.Document, node *paperdoc.Node) bool {
	for _, span := range node.Content {
		if span.Type == "math" && span.Node != nil && isTagFormula(document.Nodes[*span.Node]) {
			return true
		}
	}
	return false
}

func (p *tagPlan) add(text, owner string) {
	for _, r := range text {
		p.runes = append(p.runes, r)
		p.owners = append(p.owners, owner)
	}
}

// tagRowFormula is the tag row's display formula a synthetic occurrence key
// ("tagf-<row occurrence>-<inner formula>-<row formula>") names.
func tagRowFormula(key string) (int64, bool) {
	at := strings.LastIndex(key, "-")
	if at < 0 {
		return 0, false
	}
	row, err := strconv.ParseInt(key[at+1:], 10, 64)
	return row, err == nil
}

// accentWindow is how many runes before the cursor an accent glyph's base may lie.
const accentWindow = 3

// claim is the inner formula's node whose printed position the glyph text of a tag row's
// display formula takes: the first unused match at or after the cursor. Only an accent
// glyph preceding its base (the mover's macron) looks back: the match must lie within
// accentWindow runes before the cursor, inside the same inner formula the last claim
// took. "" for a word's glyph, an empty text, a glyph of another formula or one outside
// the plan; every match, word or formula, is used up.
func (p *tagPlan) claim(formula int64, want string) string {
	if p == nil || want == "" || !p.formulas[formula] {
		return ""
	}
	target := []rune(want)
	at := p.find(max(p.cursor, 0), len(p.runes), target, "")
	if at < 0 && p.last != "" {
		at = p.find(max(p.cursor-accentWindow, 0), p.cursor, target, p.last)
	}
	if at < 0 {
		return ""
	}
	for k := range target {
		p.used[at+k] = true
	}
	p.cursor = max(p.cursor, at+len(target))
	p.last = p.owners[at]
	return p.last
}

// find is the first position in [from, to) where target lies unused, within one owner
// (the given one when it is not empty).
func (p *tagPlan) find(from, to int, target []rune, owner string) int {
	for at := from; at+len(target) <= len(p.runes) && at < to; at++ {
		if (owner == "" || p.owners[at] == owner) && p.matches(at, target) {
			return at
		}
	}
	return -1
}

func (p *tagPlan) matches(at int, target []rune) bool {
	for k, r := range target {
		if p.used[at+k] || p.runes[at+k] != r || p.owners[at+k] != p.owners[at] {
			return false
		}
	}
	return true
}
