package papersource

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// MathML spells \hat and \widehat alike, as it does \check and \widecheck and the tildes of some fonts: which one TeX set
// is in the printed glyph alone. markAccentWidths reads it from the glyph map and writes stretchy="true" on the accents
// TeX printed wide; an accent without it is drawn narrow (mathexport). The tilde of the Times fonts comes as the sign of a wide one,
// whichever it is: printed narrow, it becomes the narrow sign.

// The wide arrow of a font for mathematics (OpenType) has no font of its own to tell it by: it is put together of shafts and a head, the narrow
// one is the head alone (papers2/0256).
const arrowHead, arrowShaft, arrowClass = "\u20d7", "\u20d6", "arrow"

// firstPrivate begins the codes the font loader gives the glyphs of a font for mathematics that no character names: its wide accents and the
// pieces of its longest ones. The accent of natural width has the code of its character (books/0004).
const firstPrivate = 0xF0000

// wideTilde is the sign the page draws wide, narrowTilde the one it draws as the accent says.
const wideTilde, narrowTilde = "~", "˜"

// extensionFont names the fonts that hold TeX's wide accents (cmex, txex, pxex, yhex, mathabx's mathx, mathptmx's zptmcm7v), and msbm with the
// widest ones of amssymb.
var extensionFont = regexp.MustCompile(`(?i)ex[a-z]{0,2}\d*$|extension|mathx|^zptmcm(?:7|r)v|^msbm\d`)

// accentClasses are the signs a narrow and a wide accent share, by class.
var accentClasses = map[string]string{"^": "hat", "ˆ": "hat", "̂": "hat", "˜": "tilde", "~": "tilde", "̃": "tilde",
	"ˇ": "check", "̌": "check", "→": arrowClass, arrowHead: arrowClass}

// printedAccents are, per formula and class, whether each accent glyph TeX shipped is a wide one, in shipout order.
type printedAccents map[int64]map[string][]bool

func (s *Source) markAccentWidths(document *paperdoc.Document) error {
	if _, ok := s.manifest[s.streamPath+".glyphs.jsonl"]; !ok {
		return nil
	}
	printed := printedAccents{}
	if _, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		printed.addPage(page)
		return true, nil
	}); err != nil {
		return err
	}
	lines := displayLines(s.retention, s.leads)
	for _, node := range document.Nodes {
		if node == nil || node.Type != "math" || node.MathML == nil {
			continue
		}
		if widths := printed.display(lines[nodeInspectionKey(node)]); widths != nil {
			markWideAccents(node, widths)
		}
	}
	return nil
}

func (p printedAccents) addPage(page glyphMapPage) {
	wideFonts := map[int64]bool{}
	for id, font := range page.Fonts {
		var number int64
		if _, err := fmt.Sscan(id, &number); err == nil {
			wideFonts[number] = extensionFont.MatchString(font.Name)
		}
	}
	g := page.Glyphs
	for at := range min(len(g.Text), len(g.Font), len(g.Formula)) {
		class, accent := accentClasses[g.Text[at]]
		if !accent || g.Formula[at] == 0 || g.Text[at] == "→" {
			continue // the arrow between two letters is no accent
		}
		if page.continuesAccent(at) {
			continue
		}
		wide := wideFonts[g.Font[at]] || page.wideForm(at)
		if class == arrowClass {
			wide = wide || at > 0 && g.Text[at-1] == arrowShaft && g.Formula[at-1] == g.Formula[at]
		}
		if p[g.Formula[at]] == nil {
			p[g.Formula[at]] = map[string][]bool{}
		}
		p[g.Formula[at]][class] = append(p[g.Formula[at]][class], wide)
	}
}

// wideForm says whether a glyph is a wide form of its character in a font for mathematics.
func (page *glyphMapPage) wideForm(at int) bool {
	return at < len(page.Glyphs.Char) && page.Glyphs.Char[at] >= firstPrivate
}

// continuesAccent says whether a glyph is a further piece of the accent before it: the pieces of one stand on one line, side by side.
func (page *glyphMapPage) continuesAccent(at int) bool {
	g := page.Glyphs
	return at > 0 && at < len(g.DY) && g.DY[at] == 0 && page.wideForm(at) && page.wideForm(at-1) &&
		g.Text[at-1] == g.Text[at] && g.Formula[at-1] == g.Formula[at]
}

// display are the accent widths of one display, the formulas of its lines in order; nil when none of them is wide or a tilde.
func (p printedAccents) display(formulas []int64) map[string][]bool {
	widths, wide := map[string][]bool{}, false
	for _, formula := range formulas {
		for class, more := range p[formula] {
			widths[class] = append(widths[class], more...)
			wide = wide || class == "tilde" || slices.Contains(more, true)
		}
	}
	if !wide {
		return nil
	}
	return widths
}

// accentMark is one accent over a base in a formula's MathML.
type accentMark struct {
	base, sign *mathml.Node
}

func collectAccents(node *mathml.Node, found map[string][]accentMark) {
	children := node.Elements()
	if node.Name == "mover" && len(children) == 2 && children[1].Name == "mo" {
		if class, ok := accentClasses[strings.TrimSpace(tokenText(children[1]))]; ok {
			found[class] = append(found[class], accentMark{base: children[0], sign: children[1]})
		}
	}
	for _, child := range children {
		collectAccents(child, found)
	}
}

func tokenText(node *mathml.Node) string {
	var builder strings.Builder
	for _, child := range node.Children {
		if child.Name == "" {
			builder.WriteString(child.Text)
		}
	}
	return builder.String()
}

func letterCount(node *mathml.Node) int {
	count := len([]rune(strings.TrimSpace(tokenText(node))))
	for _, child := range node.Elements() {
		count += letterCount(child)
	}
	return count
}

// wideMarks are the accents of one class TeX printed wide. When the formula shows as many glyphs as accents, they pair in
// order (TeX ships an accent before what it stands on, as MathML lists it); else a formula whose glyphs are all wide has
// only wide accents, and otherwise the accents over more than one letter are the wide ones.
func wideMarks(marks []accentMark, widths []bool) []accentMark {
	paired := len(marks) == len(widths)
	all := !slices.Contains(widths, false)
	wide := []accentMark{}
	for at, mark := range marks {
		if paired && widths[at] || !paired && (all || letterCount(mark.base) > 1) {
			wide = append(wide, mark)
		}
	}
	return wide
}

// narrowTildes gives the tildes TeX printed narrow the sign of a narrow one.
func narrowTildes(marks []accentMark, widths []bool) (changed bool) {
	paired, none := len(marks) == len(widths), len(widths) > 0 && !slices.Contains(widths, true)
	for at, mark := range marks {
		if (none || paired && !widths[at]) && strings.TrimSpace(tokenText(mark.sign)) == wideTilde && mark.sign.Attr("stretchy") != "true" {
			mark.sign.Children = []*mathml.Node{{Text: narrowTilde}}
			changed = true
		}
	}
	return changed
}

// markWideAccents writes stretchy="true" on a formula's accents TeX printed wide, keeping its earlier form for the
// author's stored approvals, which name it by its hash.
func markWideAccents(node *paperdoc.Node, printed map[string][]bool) {
	root := mathml.ParsePaper(*node.MathML)
	found := map[string][]accentMark{}
	collectAccents(root, found)
	changed := false
	for class, marks := range found {
		changed = narrowTildes(marks, printed[class]) || changed
		if !slices.Contains(printed[class], true) {
			continue
		}
		for _, mark := range wideMarks(marks, printed[class]) {
			if mark.sign.Attr("stretchy") == "" {
				mark.sign.Attrs = append(mark.sign.Attrs, mathml.Attribute{Name: "stretchy", Value: "true"})
				changed = true
			}
		}
	}
	if !changed {
		return
	}
	var builder strings.Builder
	writeMathMLNode(&builder, root)
	if node.MathMLFormer == "" {
		node.MathMLFormer = *node.MathML
	}
	node.MathML = new(builder.String())
}
