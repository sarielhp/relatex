package paperdoc

import (
	"regexp"
	"slices"

	"github.com/sarielhp/relatex/internal/mathml"
)

// The colours of formulas. The collector writes a coloured formula's MathML a second time with mathcolor (the math
// record's colored field) and says which formulas have a part it could not read a colour for (formula, color_unread). A
// math node keeps the plain MathML, so its content, identity and speech are those of a black formula, and the colours
// beside it.

// formulaColors are the collector's colour records by formula.
type formulaColors struct {
	// drawn are the drawing elements of each formula's MathML, coloured when any formula of the document is.
	drawn map[int64][]mathml.InkToken
	// lost are the formulas with a part of unknown colour, and wrong those whose glyphs TeX painted in another colour
	// than the formula was read with: their colours are not used.
	lost, wrong map[int64]bool
	// grounds are the colours of the cells of the formulas with a painted one (mathgrounds.go).
	grounds map[int64][]string
}

func decodeFormulaColors(formulas, typedRows []map[string]any) formulaColors {
	colors := formulaColors{drawn: map[int64][]mathml.InkToken{}, lost: map[int64]bool{}, wrong: map[int64]bool{}, grounds: map[int64][]string{}}
	for _, row := range typedRows {
		if row["kind"] != "formula" || row["type"] != "color_unread" {
			continue
		}
		formula, expected := needIntKey(row, "formula"), textValue(row["expected"])
		colors.lost[formula] = true
		if expected != "" && expected != mathml.InkBlack && expected != "other" {
			colors.wrong[formula] = true
		}
	}
	if !slices.ContainsFunc(formulas, func(row map[string]any) bool { return textValue(row["colored"]) != "" }) {
		return colors
	}
	for _, row := range formulas {
		formula, payload := needIntKey(row, "formula"), textValue(row["colored"])
		if grounds := readGrounds(payload); grounds != nil {
			colors.grounds[formula] = grounds
		}
		if payload == "" || colors.wrong[formula] {
			payload = needStrKey(row, "mathml")
		}
		colors.drawn[formula] = mathml.InkTokens(mathml.ParsePaper(payload))
	}
	return colors
}

func textValue(value any) string {
	text, _ := value.(string)
	return text
}

// lineFormulas are the formulas whose lines make one display: its own and those that continue it.
func lineFormulas(formula int64, continuation []string, formulas map[string]int64) []int64 {
	lines := []int64{formula}
	for _, row := range continuation {
		lines = append(lines, formulas[row])
	}
	return lines
}

// of are the colours of a node's MathML, made from the lines' formulas; complete is false when a part's colour is lost.
func (c formulaColors) of(source string, lines []int64) (colors []mathml.Ink, complete bool) {
	complete = true
	drawn := []mathml.InkToken{}
	for _, formula := range lines {
		complete = complete && !c.lost[formula]
		drawn = append(drawn, c.drawn[formula]...)
	}
	if !slices.ContainsFunc(drawn, func(token mathml.InkToken) bool { return token.Color != mathml.InkBlack }) {
		return nil, complete
	}
	inks, carried := mathml.CarryInks(drawn, mathml.InkTokens(mathml.ParsePaper(source)))
	if hoisted := mathml.HoistInks(inks); len(hoisted) > 0 {
		colors = hoisted
	}
	return colors, complete && carried
}

// readMathInks reads the colours of a formula's letters and those behind the cells of its arrays.
func (node *Node) readMathInks(f *fields) {
	for name, target := range map[string]*[]mathml.Ink{"math_colors": &node.MathColors, "math_grounds": &node.MathGrounds} {
		list, ok := f.rest[name].([]any)
		if !ok {
			continue
		}
		if inks, ok := readInks(list); ok {
			*target = inks
			delete(f.rest, name)
		}
	}
}

// readInks reads a list of colours by path; ok is false when an entry has another field.
func readInks(list []any) (inks []mathml.Ink, ok bool) {
	inks = make([]mathml.Ink, 0, len(list))
	for _, value := range list {
		g := newFields(asMap(value))
		inks = append(inks, mathml.Ink{Path: g.str("path"), Color: g.str("color")})
		if len(g.rest) != 0 {
			return nil, false
		}
	}
	return inks, true
}

func mathColorList(colors []mathml.Ink) []any {
	list := make([]any, len(colors))
	for index, color := range colors {
		list[index] = map[string]any{"path": color.Path, "color": color.Color}
	}
	return list
}

// KeepMathColors keeps the colours of a formula that keep allows, the others black, and reports whether any was dropped.
func (node *Node) KeepMathColors(keep func(color string) bool) bool {
	dropped := false
	for index, ink := range node.MathColors {
		if ink.Color != mathml.InkBlack && !keep(ink.Color) {
			node.MathColors[index].Color, dropped = mathml.InkBlack, true
		}
	}
	if !dropped {
		return false
	}
	tokens := mathml.InkTokens(mathml.ParsePaper(*node.MathML))
	inks := make([]mathml.Ink, len(tokens))
	for index, token := range tokens {
		inks[index] = mathml.Ink{Path: token.Path, Color: mathml.InkAt(node.MathColors, token.Path)}
	}
	node.MathColors = mathml.HoistInks(inks)
	if len(node.MathColors) == 0 {
		node.MathColors = nil
	}
	return true
}

var inkPattern = regexp.MustCompile(`\A#[0-9a-f]{6}\z`)

// checkMathColors: the colours are exactly those HoistInks gives the formula's drawing elements.
func (v *validation) checkMathColors(node *Node, math *mathml.Node) {
	if node.MathColors == nil {
		return
	}
	tokens := mathml.InkTokens(math)
	inks := make([]mathml.Ink, len(tokens))
	for index, token := range tokens {
		inks[index] = mathml.Ink{Path: token.Path, Color: mathml.InkAt(node.MathColors, token.Path)}
	}
	if len(node.MathColors) == 0 || !slices.Equal(mathml.HoistInks(inks), node.MathColors) ||
		slices.ContainsFunc(node.MathColors, func(ink mathml.Ink) bool { return !inkPattern.MatchString(ink.Color) }) {
		fail("Invalid formula colours")
	}
}
