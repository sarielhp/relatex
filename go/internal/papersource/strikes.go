package papersource

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/artifacts"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/pdfpaint"
)

// Struck parts of formulas (the cancel package): TeX draws the stroke with glyphs of LaTeX's line fonts, which have no
// character, so the collector's MathML holds empty boxes for them. The glyph map says which glyphs TeX shipped in which
// formula, and their slope; mathml.ReadStrikes needs both to agree. A line in a formula that is no such stroke (the arrow of
// \cancelto, a \line of the author's own) is declared as lost.

// fallingLines is the first code of the falling lines in a line font: LaTeX's \@linechar adds it for a negative slope.
const fallingLines = 64

// shippedLine is one glyph of a line font, with its page and its place among the page's line glyphs.
type shippedLine struct {
	mathml.LineGlyph
	page  int64
	place int
}

// lineRuns are the line glyphs of each formula, in shipout order, those inside a picture left out; pages counts
// all of each page.
type lineRuns struct {
	formulas map[int64][]shippedLine
	pages    map[int64]int
}

func (s *Source) lineRuns() (lineRuns, error) {
	runs := lineRuns{formulas: map[int64][]shippedLine{}, pages: map[int64]int{}}
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		runs.addPage(page)
		return true, nil
	})
	return runs, err
}

func (r *lineRuns) addPage(page glyphMapPage) {
	fonts := map[int64]bool{}
	for id, font := range page.Fonts {
		if number, err := strconv.ParseInt(id, 10, 64); err == nil && pdfpaint.IsLineFont(font.Name) {
			fonts[number] = true
		}
	}
	if len(fonts) == 0 {
		return
	}
	g, number := page.Glyphs, int64(page.Page)
	var x, y int64
	for at := range min(len(g.Font), len(g.Char), len(g.DX), len(g.DY), len(g.Formula), len(g.Flags)) {
		x, y = x+g.DX[at], y+g.DY[at]
		if !fonts[g.Font[at]] {
			continue
		}
		line := shippedLine{page: number, place: r.pages[number]}
		r.pages[number]++
		if g.Formula[at] == 0 || at < len(g.Picture) && g.Picture[at] != 0 {
			continue
		}
		size := page.Metrics[fmt.Sprintf("%d:%d", g.Font[at], g.Char[at])]
		_, transformed := page.Matrices[strconv.Itoa(at+1)]
		if len(size) == 3 && !transformed && g.Flags[at]&unknownPosition == 0 { // else it stays without a size, and no stroke is read of it
			line.LineGlyph = mathml.LineGlyph{X: geometry.SPToBP(float64(x)), Y: -geometry.SPToBP(float64(y)),
				Width: geometry.SPToBP(float64(size[0])), Height: geometry.SPToBP(float64(size[1])), Up: g.Char[at] < fallingLines}
		}
		r.formulas[g.Formula[at]] = append(r.formulas[g.Formula[at]], line)
	}
}

// markStrikes writes the struck parts of the document's formulas as menclose.
func (s *Source) markStrikes(document *paperdoc.Document) error {
	if _, ok := s.manifest[s.streamPath+".glyphs.jsonl"]; !ok {
		return nil
	}
	if _, ok := s.manifest[artifacts.Canonical(s.streamPath)]; !ok {
		return nil
	}
	runs, err := s.lineRuns()
	if err != nil || len(runs.formulas) == 0 {
		return err
	}
	for _, struck := range documentLines(document, s.retention, runs.formulas) {
		all := len(struck.nodes) > 0
		for _, node := range struck.nodes {
			all = strikeFormula(node, struck.lines) && all
		}
		if !all {
			s.declareUnreadStroke(struck)
		}
	}
	return nil
}

// formulaPlaces is where the source of each formula is, for the declarations about it. The rows of a numbered display have no source of
// their own: theirs is that of the formulas TeX read in the display.
func formulaPlaces(records []map[string]any) map[int64]string {
	places, displays := map[int64]string{}, map[int64]string{}
	for _, record := range records {
		formula, ok := record["formula"].(int64)
		if !ok || record["kind"] != "math" {
			continue
		}
		entity, _ := record["entity"].(int64)
		place := recordPlace(record)
		if place != "" && entity != 0 {
			displays[entity] = place
		}
		places[formula] = cmp.Or(place, displays[entity], "its source line is not recorded")
	}
	return places
}

// declareUnreadStroke says which formula has a line that the document does not show.
func (s *Source) declareUnreadStroke(struck *struckFormula) {
	name := "a formula the document does not have"
	if len(struck.nodes) > 0 {
		first := slices.MinFunc(struck.nodes, func(a, b *paperdoc.Node) int { return cmp.Compare(a.ID, b.ID) })
		name = "the formula «" + mathml.FormulaText(*first.MathML) + "»"
	}
	s.diagnostics.Add("math.stroke_unread", fmt.Sprintf("a line TeX draws in %s (%s) is no \\cancel, \\bcancel or \\xcancel over a part of it "+
		"(the arrow of \\cancelto, a word struck out in text, a \\line); the line is not shown", name, s.ownerHints.mathPlaces[struck.formula]), nil)
}

// struckFormula is a formula with line glyphs, its number and the document's nodes of it, none when the document does not have it.
type struckFormula struct {
	formula int64
	nodes   []*paperdoc.Node
	lines   []shippedLine
}

// formulaOwners are the document's formulas by number, the numbers in order.
type formulaOwners struct {
	numbers []int64
	nodes   map[int64][]*paperdoc.Node
}

func formulaNodes(document *paperdoc.Document, retention []MathOccurrence) formulaOwners {
	formulas, owners := occurrenceFormulas(retention), formulaOwners{nodes: map[int64][]*paperdoc.Node{}}
	for _, node := range document.Nodes {
		if node == nil || node.Type != "math" || node.MathML == nil {
			continue
		}
		if formula, ok := formulas[nodeInspectionKey(node)]; ok {
			owners.nodes[formula] = append(owners.nodes[formula], node)
		}
	}
	owners.numbers = slices.Sorted(maps.Keys(owners.nodes))
	return owners
}

// of is the document's formula that a shipped one belongs to. A formula set inside a display (a cell of an alignment) has a number
// of its own, below that of the display, which TeX closes later.
func (o formulaOwners) of(formula int64) (int64, bool) {
	at, _ := slices.BinarySearch(o.numbers, formula)
	if at == len(o.numbers) {
		return 0, false
	}
	return o.numbers[at], true
}

// documentLines gives the line glyphs to the document's formulas.
func documentLines(document *paperdoc.Document, retention []MathOccurrence, lines map[int64][]shippedLine) []*struckFormula {
	owners, found := formulaNodes(document, retention), map[int64]*struckFormula{}
	struck := []*struckFormula{}
	for _, formula := range slices.Sorted(maps.Keys(lines)) {
		owner, _ := owners.of(formula)
		if found[owner] == nil {
			found[owner] = &struckFormula{formula: cmp.Or(owner, formula), nodes: owners.nodes[owner]}
			struck = append(struck, found[owner])
		}
		found[owner].lines = append(found[owner].lines, lines[formula]...)
	}
	return struck
}

// strikeFormula rewrites one formula and carries its colours; it reports whether every line glyph is a stroke's.
func strikeFormula(node *paperdoc.Node, lines []shippedLine) bool {
	root := mathml.ParsePaper(*node.MathML)
	colors, grounds := elementColors(node, root), mathml.ReadGrounds(root, node.MathGrounds)
	strikes, all := mathml.ReadStrikes(root, lineGlyphs(lines))
	if len(strikes) == 0 {
		return all
	}
	var builder strings.Builder
	writeMathMLNode(&builder, root)
	if node.MathMLFormer == "" {
		node.MathMLFormer = *node.MathML
	}
	node.MathML = new(builder.String())
	colors.write(node, root)
	node.MathGrounds = mathml.WriteGrounds(root, grounds)
	return all
}

// drawnColors are the colours of a formula's elements, kept while its tree is rewritten.
type drawnColors map[*mathml.Node]string

func elementColors(node *paperdoc.Node, root *mathml.Node) drawnColors {
	colors := drawnColors{}
	for _, token := range mathml.InkTokens(root) {
		colors[token.Element] = mathml.InkAt(node.MathColors, token.Path)
	}
	return colors
}

// write gives a node the colours of the rewritten tree.
func (c drawnColors) write(node *paperdoc.Node, root *mathml.Node) {
	inks := []mathml.Ink{}
	for _, token := range mathml.InkTokens(root) {
		inks = append(inks, mathml.Ink{Path: token.Path, Color: cmp.Or(c[token.Element], mathml.InkBlack)})
	}
	setMathColors(node, inks)
}

func lineGlyphs(lines []shippedLine) []mathml.LineGlyph {
	glyphs := make([]mathml.LineGlyph, len(lines))
	for index, line := range lines {
		glyphs[index] = line.LineGlyph
	}
	return glyphs
}

func setMathColors(node *paperdoc.Node, inks []mathml.Ink) {
	node.MathColors = nil
	if hoisted := mathml.HoistInks(inks); len(hoisted) > 0 {
		node.MathColors = hoisted
	}
}

// colorStrikes gives each stroke the colour the PDF paints it in (\CancelColor, or the colour around the formula).
// painted are the inks of the PDF's line glyphs by page.
func (s *Source) colorStrikes(document *paperdoc.Document, painted map[int64][]string) error {
	if !slices.ContainsFunc(slices.Collect(maps.Values(document.Nodes)), struckOut) {
		return nil
	}
	runs, err := s.lineRuns()
	if err != nil {
		return err
	}
	unread := int64(0)
	for _, struck := range documentLines(document, s.retention, runs.formulas) {
		complete := true
		for _, node := range struck.nodes {
			complete = colorFormulaStrikes(node, struck.lines, runs.pages, painted) && complete
		}
		if !complete {
			unread++
		}
	}
	if unread > 0 {
		s.diagnostics.Add("math.color_unread", fmt.Sprintf("%d formulas have a stroke (\\cancel) whose colour could not be read; "+
			"it is shown in the text's colour", unread), unread)
	}
	return nil
}

// struckOut is whether a node is a formula with a struck part.
func struckOut(node *paperdoc.Node) bool {
	return node != nil && node.MathML != nil && strings.Contains(*node.MathML, "<"+mathml.StrikeElement)
}

// colorFormulaStrikes colours the strokes of one formula; it reports whether all colours were read. The formula as it was
// before its strokes were written says which glyphs drew each one.
func colorFormulaStrikes(node *paperdoc.Node, lines []shippedLine, pages map[int64]int, painted map[int64][]string) bool {
	if !struckOut(node) {
		return true
	}
	strikes, _ := mathml.ReadStrikes(mathml.ParsePaper(node.MathMLFormer), lineGlyphs(lines))
	inks, next, complete := []mathml.Ink{}, 0, true
	for _, token := range mathml.InkTokens(mathml.ParsePaper(*node.MathML)) {
		ink := mathml.Ink{Path: token.Path, Color: mathml.InkAt(node.MathColors, token.Path)}
		if token.Element.Name == mathml.StrikeElement {
			ink.Color = ""
			if next < len(strikes) {
				ink.Color = strikeColor(strikes[next], lines, pages, painted)
			}
			next, complete = next+1, complete && ink.Color != ""
		}
		ink.Color = cmp.Or(ink.Color, mathml.InkBlack)
		inks = append(inks, ink)
	}
	setMathColors(node, inks)
	return complete
}

// strikeColor is the one colour of a stroke's glyphs, "" when they have none or the page's line glyphs are not the PDF's.
func strikeColor(strike mathml.Strike, lines []shippedLine, pages map[int64]int, painted map[int64][]string) string {
	color := ""
	for _, at := range strike.Glyphs {
		line := lines[at]
		inks := painted[line.page]
		if len(inks) != pages[line.page] || color != "" && inks[line.place] != color {
			return ""
		}
		color = inks[line.place]
	}
	return color
}
