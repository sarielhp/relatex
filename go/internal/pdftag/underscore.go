package pdftag

import (
	"strings"

	"github.com/sarielhp/relatex/internal/glyphowner"
)

// Underscores drawn as rules. LaTeX's \_ in a font with no underscore glyph (the ae package's aer
// fonts) is a short rule on the baseline: the ordinary PDF has no glyph there and a reader reading
// the tagged PDF's marked content gets the text without the "_" the document has.
//
// The product decides from the collector's record, not from the rule's shape: TeX's glyph owners
// (glyphowner) hold an entry of text "_" for the shipped rule, at the rule's left end on its baseline,
// owned by the node the source character belongs to. A painted horizontal path whose left end and
// lower edge lie on such an entry (within ruleOnEntry, the owners' rounding) is that entry's rule and is
// marked inside the node's leaf with /ActualText "_". Each entry binds one path, and a leaf takes no
// more rules than its model text has underscores; a path with no entry (a table rule, a drawn line, an
// underscore the document does not have) stays an ordinary path.

const (
	ruleOnEntry = 0.05 // bp: the owners' positions are rounded to 0.01 bp
	ruleText    = "_"  // what the rule is, in the model and as /ActualText
)

// ruleCandidate is a horizontal path painted as a rule: its left end and lower edge in TeX's frame.
type ruleCandidate struct{ x, y float64 }

// pageRules gives the underscore rules of a page their leaves: item index → leaf.
func (t *tagger) pageRules(page *prepared) map[int]string {
	if t.owners == nil || page.failure != "" || page.mapper == nil {
		return nil
	}
	owners, found := ownerPage(t.owners.Pages, page.number)
	if !found {
		return nil
	}
	var owned []int
	for i, text := range owners.Text {
		if text == ruleText && owners.Leaf[i] > 0 {
			owned = append(owned, i)
		}
	}
	if len(owned) == 0 {
		return nil
	}
	rules, taken := map[int]string{}, map[string]int{}
	for index, entry := range page.items {
		candidate, ok := ruleOf(entry, page.mapper.frame)
		if !ok {
			continue
		}
		for slot, i := range owned {
			if i < 0 || !onEntry(candidate, owners.X[i], owners.Y[i]) {
				continue
			}
			leaf := t.owners.Owner(owners, i)
			if _, isLeaf := t.builder.leaves[leaf]; !isLeaf || !textRoles[t.roleOf(leaf)] ||
				taken[leaf] >= strings.Count(t.leafText[leaf].text, ruleText) {
				break
			}
			taken[leaf]++
			owned[slot] = -1
			rules[index] = leaf
			break
		}
	}
	return rules
}

func ownerPage(pages []glyphowner.Page, number int) (glyphowner.Page, bool) {
	for _, p := range pages {
		if p.Number == number {
			return p, true
		}
	}
	return glyphowner.Page{}, false
}

func onEntry(candidate ruleCandidate, x, y float64) bool {
	return abs(candidate.x-x) <= ruleOnEntry && abs(candidate.y-y) <= ruleOnEntry
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// ruleOf is a path item painted as a horizontal rule: a stroked line or a filled rectangle with a
// thickness and no height beyond it.
func ruleOf(entry item, frame pageFrame) (ruleCandidate, bool) {
	if entry.kind != kindPaint || !entry.boxed {
		return ruleCandidate{}, false
	}
	height := entry.box[3] - entry.box[1]
	var thick float64
	switch entry.op.operator {
	case "S":
		thick = entry.stroke
		if height > 1e-6 {
			return ruleCandidate{}, false
		}
	case "f", "F":
		thick = height
	default:
		return ruleCandidate{}, false
	}
	if thick <= 0 || entry.box[2] <= entry.box[0] {
		return ruleCandidate{}, false
	}
	// The lower edge of the rule on the page is its baseline in the owners' record.
	lx, ly := frame.layout(entry.box[0], float64((entry.box[1]+entry.box[3])/2))
	x, y := frame.tex(lx, ly)
	return ruleCandidate{x: x, y: y + float64(thick/2)}, true
}

// readRule is the text a rule's /ActualText gives the reader: the "_" written around a rule path
// (rule), read from the tagged PDF's content as a reader reads a glyph's /ActualText (readGlyphs).
func readRule(entry item) (string, bool) {
	if entry.kind != kindPaint || entry.mcid < 0 || entry.actual.sequence == 0 || entry.actual.text != ruleText {
		return "", false
	}
	return entry.actual.text, true
}
