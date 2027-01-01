package papersource

import (
	"cmp"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A formula in a raised box, as the $1$ of \textsuperscript{$1$}, is recorded as the bare formula: the formula of the box around it is no part
// of the document, and the page wrote the numbers behind the names of aa's authors at full size on the line (papers4/1116). TeX printed them
// small and above the line of the words beside them, which is what a superscript without a base is. The $7$ of \textsubscript{$7$} is the
// same below the line.

const (
	// scriptShare is the largest share of the words' size a superscript has.
	scriptShare = 0.85
	// leastRaise and mostRaise bound how far a superscript stands above the line of its words, in their size.
	leastRaise, mostRaise = 0.15, 0.7
	// leastDrop and mostDrop are the same of a subscript below the line.
	leastDrop, mostDrop = 0.08, 0.5
	// scriptGap is how far from its word a script stands at most, in the word's size: the text of a note's mark begins a quad behind it.
	scriptGap = 2
)

// wordGlyph is a letter of the text: its page, its line in bp down the page and its size.
type wordGlyph struct {
	page       int64
	base, size float64
	// left and right are its sides, both 0 where they are not known.
	left, right float64
}

// raisedFormula is what is printed of a formula, and the letters of the text just before it and just after it.
type raisedFormula struct {
	glyphs        []mathml.PrintedGlyph
	before, after wordGlyph
}

// markRaisedFormulas writes each formula of a sentence that TeX printed as a superscript or subscript as one.
func (s *Source) markRaisedFormulas(document *paperdoc.Document) error {
	inline := inlineFormulas(document)
	if len(inline) == 0 {
		return nil
	}
	owners := formulaNodes(document, s.retention)
	// Only the letters of the formula itself: one of a running head, which the document does not hold, is counted to the next formula of the text,
	// and the p of "Let $p$ be odd" had the place of the p of "K(Z_p, 2)" over the page before (papers2/0430).
	wanted := func(formula int64) (int64, bool) {
		owner, ok := owners.of(formula)
		return owner, ok && owner == formula && len(owners.nodes[owner]) == 1 && inline[owners.nodes[owner][0].ID]
	}
	printed := map[int64]*raisedFormula{}
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		readRaised(page, wanted, printed)
		return true, nil
	})
	for formula, found := range printed {
		node := owners.nodes[formula][0]
		if name := found.script(mathml.ParsePaper(*node.MathML)); name != "" {
			writeAsScript(node, name)
		}
	}
	return err
}

// inlineFormulas are the formulas that stand among the words of a paragraph or cell.
func inlineFormulas(document *paperdoc.Document) map[string]bool {
	inline := map[string]bool{}
	for _, node := range document.Nodes {
		if node == nil || node.Type == "display_math" {
			continue
		}
		eachContentList(node.Content, func(list []*paperdoc.Span) {
			for _, span := range list {
				if span != nil && span.Type == "math" && span.Node != nil {
					inline[*span.Node] = true
				}
			}
		})
	}
	return inline
}

// readRaised adds the wanted formulas of a page, each with the letters of the text beside it.
func readRaised(page glyphMapPage, wanted func(int64) (int64, bool), printed map[int64]*raisedFormula) {
	glyphs := map[int64][]mathml.PrintedGlyph{}
	addPrintedGlyphs(page, wanted, glyphs)
	if len(glyphs) == 0 || !wholeGlyphs(page) || len(page.Glyphs.Formula) != len(page.Glyphs.Text) {
		return
	}
	var word wordGlyph
	var waiting []*raisedFormula
	x, y := int64(0), int64(0)
	for at, formula := range page.Glyphs.Formula {
		x, y = x+page.Glyphs.DX[at], y+page.Glyphs.DY[at]
		if formula == 0 {
			letter, ok := page.wordGlyph(at, x, y)
			if !ok {
				continue
			}
			word = letter
			for _, found := range waiting {
				found.after = word
			}
			waiting = nil
			continue
		}
		owner, ok := wanted(formula)
		if !ok || printed[owner] != nil || len(glyphs[owner]) == 0 || page.turned(at) {
			continue
		}
		printed[owner] = &raisedFormula{glyphs: glyphs[owner], before: word}
		waiting = append(waiting, printed[owner])
	}
}

// turned tells whether a glyph is printed turned: a sign in a \rotatebox stands off the line by its turn, and is no script.
func (p *glyphMapPage) turned(at int) bool {
	own, ok := p.matrix(at)
	return ok && (math.Abs(own[1]) > 0.001 || own[0] < 0)
}

// wordGlyph is a letter of the text at a known place.
func (p *glyphMapPage) wordGlyph(at int, x, y int64) (wordGlyph, bool) {
	g := &p.Glyphs
	font := p.Fonts[strconv.FormatInt(g.Font[at], 10)]
	known := g.Owner[at] != 0 && g.Flags[at]&unknownPosition == 0 && font.Size > 0 && len(p.Metrics[fmt.Sprintf("%d:%d", g.Font[at], g.Char[at])]) == 3
	box := glyphBox(*p, at, x, y)
	return wordGlyph{page: int64(p.Page), base: bigPoints(y), size: bigPoints(font.Size), left: box[0], right: box[2]}, known
}

// script is "msup" where the letters of the formula that stand on its line are smaller than the text beside it and above its line, "msub"
// where they are below it, and nothing where the formula is no script.
func (f *raisedFormula) script(root *mathml.Node) string {
	line := mathml.ReadTextLine(root, f.glyphs)
	if line == nil || line.Unplaced {
		return ""
	}
	return cmp.Or(f.carriedBy(f.before, line), f.carriedBy(f.after, line))
}

// carriedBy is the script a formula is beside a letter, where it stands close to it.
func (f *raisedFormula) carriedBy(word wordGlyph, line *mathml.PrintedGlyph) string {
	left, right := math.Inf(1), math.Inf(-1)
	for _, glyph := range f.glyphs {
		if glyph.Page == word.page && glyph.Right > glyph.Left {
			left, right = min(left, glyph.Left), max(right, glyph.Right)
		}
	}
	if word.right > word.left && max(left-word.right, word.left-right) > scriptGap*word.size && left < right {
		return ""
	}
	return word.carries(line)
}

func (w wordGlyph) carries(script *mathml.PrintedGlyph) string {
	raise := w.base - script.Y
	switch {
	case w.page != script.Page || script.Size > scriptShare*w.size:
		return ""
	case raise >= leastRaise*w.size && raise <= mostRaise*w.size:
		return "msup"
	case -raise >= leastDrop*w.size && -raise <= mostDrop*w.size:
		return "msub"
	}
	return ""
}

// writeAsScript makes a formula the superscript or subscript of nothing, keeping its earlier form for the author's stored approvals. The TeX
// the author typed for the formula alone, if it was found, is not that of the script.
func writeAsScript(node *paperdoc.Node, name string) {
	root := mathml.ParsePaper(*node.MathML)
	content := root.Children
	if len(root.Elements()) != 1 {
		content = []*mathml.Node{{Name: "mrow", Children: content}}
	}
	script := &mathml.Node{Name: name, Children: append([]*mathml.Node{{Name: "mrow"}}, content...)}
	root.Children = []*mathml.Node{script}
	var written strings.Builder
	writeMathMLNode(&written, root)
	if node.MathMLFormer == "" {
		node.MathMLFormer = *node.MathML
	}
	node.MathML = new(written.String())
	node.Tex = map[string]any{"status": "unavailable", "reason": "math.source_unlocated"}
}
