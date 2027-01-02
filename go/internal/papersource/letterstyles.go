package papersource

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/artifacts"
	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The styles of the letters in formulas, read off the glyph map: it has the font of every glyph TeX printed and the formula it
// is in. The collector knows the alphabet of the fonts it has a profile of; the letters of the others came as plain ones, and a
// paper with \let\vec\mathbf in Times had no vectors.

// formulaLetters are the characters TeX printed in each formula, in the order it shipped them, and how many letters the
// document has outside its formulas, all and in a sans-serif font.
type formulaLetters struct {
	formulas    map[int64][]mathml.PrintedLetter
	fonts       map[string]mathml.LetterStyle
	words, sans int
	epsilons    map[int64]epsilonForms
}

func (s *Source) formulaLetters() (*formulaLetters, error) {
	letters := &formulaLetters{formulas: map[int64][]mathml.PrintedLetter{}, fonts: map[string]mathml.LetterStyle{}, epsilons: map[int64]epsilonForms{}}
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		letters.addPage(page)
		return true, nil
	})
	return letters, err
}

// addPage reads a page. The labels of a picture are the picture's, and a saved box TeX sets again has no letters of its own.
func (l *formulaLetters) addPage(page glyphMapPage) {
	styles, names := map[int64]mathml.LetterStyle{}, map[int64]string{}
	for id, font := range page.Fonts {
		if number, err := strconv.ParseInt(id, 10, 64); err == nil {
			styles[number], names[number] = l.style(font.Name), font.Name
		}
	}
	g := page.Glyphs
	for at := range min(len(g.Text), len(g.Font), len(g.Formula)) {
		if at < len(g.Picture) && g.Picture[at] != 0 || at < len(g.Copy) && g.Copy[at] != 0 {
			continue
		}
		slot := int64(-1)
		if at < len(g.Char) {
			slot = g.Char[at]
		}
		style := slotStyle(names[g.Font[at]], styles[g.Font[at]], g.Text[at], slot)
		if formula := g.Formula[at]; formula != 0 {
			l.formulas[formula] = append(l.formulas[formula], mathml.PrintedLetter{Text: g.Text[at], Style: style,
				Roundhand: style.Alphabet == "script" && roundhandFont.MatchString(names[g.Font[at]])})
			l.epsilon(formula, g.Text[at], names[g.Font[at]])
		} else if strings.ContainsFunc(g.Text[at], unicode.IsLetter) {
			l.words++
			if style.Alphabet == "sans-serif" {
				l.sans++
			}
		}
	}
}

func (l *formulaLetters) style(font string) mathml.LetterStyle {
	style, known := l.fonts[font]
	if !known {
		style = fontLetterStyle(font)
		l.fonts[font] = style
	}
	return style
}

// withoutTextFont makes the sans-serif letters plain in a document whose text is sans-serif (a deck of slides): there the font
// tells no letter from another.
func (l *formulaLetters) withoutTextFont() {
	if 2*l.sans <= l.words {
		return
	}
	for _, letters := range l.formulas {
		for index := range letters {
			if letters[index].Style.Alphabet == "sans-serif" {
				letters[index].Style.Alphabet = ""
			}
		}
	}
}

// writeLetterStyles gives the letters of the document's formulas the styles TeX printed them in, and declares the letters with a
// style that is lost. It comes after the author's TeX is compared with the collector's formulas, which have none of these styles.
func (s *Source) writeLetterStyles(document *paperdoc.Document) error {
	if _, ok := s.manifest[s.streamPath+".glyphs.jsonl"]; !ok {
		return nil
	}
	if _, ok := s.manifest[artifacts.Canonical(s.streamPath)]; !ok {
		return nil
	}
	letters, err := s.formulaLetters()
	if err != nil || len(letters.formulas) == 0 {
		return err
	}
	letters.withoutTextFont()
	lost := lostStyles{}
	lines := displayLines(s.retention, s.leads)
	for _, id := range slices.Sorted(maps.Keys(document.Nodes)) {
		node := document.Nodes[id]
		if node == nil || node.Type != "math" || node.MathML == nil {
			continue
		}
		printed := []mathml.PrintedLetter{}
		formulas := lines[nodeInspectionKey(node)]
		for _, formula := range formulas {
			printed = append(printed, letters.formulas[formula]...)
		}
		letters.writeEpsilons(node, formulas)
		if missing := styleFormula(node, printed); len(missing) > 0 {
			lost.add(missing, *node.MathML, s.ownerHints.mathPlaces[formulas[0]])
		}
	}
	lost.declare(s.diagnostics)
	return nil
}

// displayLines are the formulas TeX set for each math occurrence: its own, and those of the further lines of its display. leads
// is the first occurrence of the display each further line is in.
func displayLines(retention []MathOccurrence, leads map[string]string) map[string][]int64 {
	lines := map[string][]int64{}
	for _, occurrence := range retention {
		if occurrence.Formula <= 0 {
			continue
		}
		id := cmp.Or(leads[occurrence.ID], occurrence.ID)
		lines[id] = append(lines[id], occurrence.Formula)
	}
	return lines
}

// styleFormula writes the styles of one formula's letters and carries its colours. It gives back the letters whose style is lost.
func styleFormula(node *paperdoc.Node, printed []mathml.PrintedLetter) []string {
	italic := slices.ContainsFunc(printed, func(letter mathml.PrintedLetter) bool { return letter.Style.Italic })
	slanted, upright := italic && strings.Contains(*node.MathML, "<mtext"), italic && strings.Contains(*node.MathML, `mathvariant="normal"`)
	if !slanted && !upright && !slices.ContainsFunc(printed, func(letter mathml.PrintedLetter) bool { return letter.Styled() }) {
		return nil
	}
	root := mathml.ParsePaper(*node.MathML)
	colors := elementColors(node, root)
	changed, lost := mathml.StyleLetters(root, printed)
	if slanted && mathml.SlantWords(root, printed) {
		changed = true
	}
	if upright && mathml.ItalicLetters(root, printed) {
		changed = true
	}
	if mathml.SeparateScriptLetters(root) {
		changed = true
	}
	marked, unmarked := mathml.MarkRoundhand(root, printed)
	lost = append(lost, unmarked...)
	if changed || marked {
		var builder strings.Builder
		writeMathMLNode(&builder, root)
		if node.MathMLFormer == "" {
			node.MathMLFormer = *node.MathML
		}
		node.MathML = new(builder.String())
		colors.write(node, root)
	}
	return lost
}

// lostStyles are the letters whose printed style is lost in a formula, each set of them with the number of its formulas.
type lostStyles map[string]*lostStyle

type lostStyle struct {
	formulas    int64
	text, place string
}

func (l lostStyles) add(letters []string, source, place string) {
	slices.Sort(letters)
	key := strings.Join(slices.Compact(letters), " ")
	if l[key] == nil {
		l[key] = &lostStyle{text: mathml.FormulaText(source), place: place}
	}
	l[key].formulas++
}

func (l lostStyles) declare(diags *diagnostics.Diagnostics) {
	for _, letters := range slices.Sorted(maps.Keys(l)) {
		lost := l[letters]
		diags.Add("math.letter_style_lost", fmt.Sprintf("the letters «%s» are printed in bold or in another alphabet (calligraphic, blackboard, "+
			"sans-serif) and are not so in %d formulas of the export; the first is «%s» (%s)", letters, lost.formulas, lost.text, lost.place), lost.formulas)
	}
}
