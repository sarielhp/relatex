package papersource

import (
	"math"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/confusables"
	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A formula of one sign in a turned box of the text, {\rotatebox{45}{$\blacksquare$}}, prints the sign it looks like: ◆ (papers5/1407, "the black
// diamond"). The collector reads the turns inside a formula (tex/relatex-external-boxes.lua); this box is the paragraph's, and the glyph map
// has its matrix.

// markTurnedSigns writes the formulas that are one sign, turned alone, as the sign they look like, and such signs of the text.
func (s *Source) markTurnedSigns(document *paperdoc.Document) error {
	if _, ok := s.manifest[s.streamPath+".glyphs.jsonl"]; !ok {
		return nil
	}
	signs, counts, words := map[int64][2]string{}, map[int64]int{}, turnedWords{}
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		for at, formula := range page.Glyphs.Formula {
			if at >= len(page.Glyphs.Text) {
				continue
			}
			if formula == 0 {
				words.add(&page, at)
				continue
			}
			counts[formula]++
			if turn, ok := page.turnedAlone(at); ok {
				if sign, other := confusables.OnTurnedRing(page.Glyphs.Text[at], turn); other {
					signs[formula] = [2]string{page.Glyphs.Text[at], sign}
				}
			}
		}
		return true, nil
	})
	if err != nil {
		return err
	}
	words.write(document)
	if len(signs) == 0 {
		return nil
	}
	s.turnFormulas(document, signs, counts)
	return nil
}

// turnFormulas writes the signs that are all their formula prints as they look.
func (s *Source) turnFormulas(document *paperdoc.Document, signs map[int64][2]string, counts map[int64]int) {
	owners := formulaNodes(document, s.retention)
	for formula, sign := range signs {
		if counts[formula] != 1 {
			continue
		}
		for _, node := range owners.nodes[formula] {
			turnFormula(node, sign[0], sign[1])
		}
	}
}

// turnedWords are the signs of the text that a turn makes into another: what each of them looks like at every place it is printed. A text says
// nothing of its turns, so a sign is written as it looks only where the paper prints it in no other way: \rotatebox{90}{\ding{115}}, the mark of a
// curve in a caption (papers3/0726).
type turnedWords map[string]map[string]int

func (w turnedWords) add(page *glyphMapPage, at int) {
	sign := page.Glyphs.Text[at]
	looks, ok := confusables.OnTurnedRing(sign, 0)
	if !ok {
		return
	}
	if turn, alone := page.turnedAlone(at); alone {
		looks, _ = confusables.OnTurnedRing(sign, turn)
	}
	if w[sign] == nil {
		w[sign] = map[string]int{}
	}
	w[sign][looks]++
}

// write sets the signs that are pieces of the text by themselves, all of them that are printed.
func (w turnedWords) write(document *paperdoc.Document) {
	for sign, looks := range w {
		for image, count := range looks {
			if len(looks) > 1 || image == sign || image == "" {
				continue
			}
			spans, captions := piecesOf(document, sign)
			if len(spans) != count {
				continue
			}
			for _, span := range spans {
				span.Text = new(strings.ReplaceAll(*span.Text, sign, image))
			}
			for _, caption := range captions {
				caption.Body = strings.ReplaceAll(caption.Body, sign, image)
			}
		}
	}
}

// piecesOf are the pieces of the text that hold a sign, nil where one holds words as well, and the captions that repeat it.
func piecesOf(document *paperdoc.Document, sign string) (spans []*paperdoc.Span, captions []*paperdoc.CaptionParts) {
	whole := true
	for _, node := range document.Nodes {
		if node == nil {
			continue
		}
		eachContentList(node.Content, func(list []*paperdoc.Span) {
			for _, span := range list {
				if span == nil || span.Text == nil || !strings.Contains(*span.Text, sign) {
					continue
				}
				whole = whole && strings.TrimSpace(*span.Text) == sign
				spans = append(spans, span)
			}
		})
		if node.Semantics != nil && node.Semantics.CaptionParts != nil {
			captions = append(captions, node.Semantics.CaptionParts)
		}
	}
	if !whole {
		return nil, nil
	}
	return spans, captions
}

// turnFormula writes a formula whose only sign is the first as the second. One whose own box is turned has the second already.
func turnFormula(node *paperdoc.Node, printed, sign string) {
	root := mathml.ParsePaper(*node.MathML)
	tokens := mathml.InkTokens(root)
	if len(tokens) != 1 || len(tokens[0].Element.Children) != 1 {
		return
	}
	text := tokens[0].Element.Children[0]
	if strings.ReplaceAll(strings.TrimSpace(text.Text), "◼", "■") != printed {
		return
	}
	text.Text = sign
	var builder strings.Builder
	writeMathMLNode(&builder, root)
	if node.MathMLFormer == "" {
		node.MathMLFormer = *node.MathML
	}
	node.MathML = new(builder.String())
}

// turnedAlone is the part of a full circle a glyph is turned by, when the glyphs beside it are not turned with it (as in a table printed
// sideways, which stands upright on the page). Two signs side by side on the page's own line are turned one by one.
func (p *glyphMapPage) turnedAlone(at int) (float64, bool) {
	own, ok := p.matrix(at)
	if !ok || math.Abs(own[0]-own[3]) > 0.001 || math.Abs(own[1]+own[2]) > 0.001 || math.Abs(math.Hypot(own[0], own[1])-1) > 0.001 {
		return 0, false
	}
	for _, later := range []int{at, at + 1} {
		beside := 2*later - 1 - at
		if other, known := p.matrix(beside); known && other == own && !p.sideBySide(later) && !p.goesBack(later, own) {
			return 0, false
		}
	}
	return math.Atan2(own[1], own[0]) / (2 * math.Pi), true
}

// sideBySide tells whether a glyph stands to the right of the one before it on the page. In text turned by a quarter or an eighth the next
// one is further along the turned line, and in text upside down it is to the left.
func (p *glyphMapPage) sideBySide(at int) bool {
	if at >= len(p.Glyphs.DX) || at >= len(p.Glyphs.DY) {
		return false
	}
	const level = 3 * 65781.76 // sp
	across, down := p.Glyphs.DX[at], math.Abs(float64(p.Glyphs.DY[at]))
	return down < level && float64(across) > 2*down
}

// goesBack tells whether a glyph stands where text turned by the matrix never goes on: a line back, or back along its line and on no new one.
// The second of two signs upside down on successive lines of the page is such a one. In text turned by less than a half a line back can be
// the next cell of a table, further along.
func (p *glyphMapPage) goesBack(at int, turn [4]float64) bool {
	if at >= len(p.Glyphs.DX) || at >= len(p.Glyphs.DY) {
		return false
	}
	const level, line = 3, 8 // bp
	x, y := bigPoints(p.Glyphs.DX[at]), bigPoints(p.Glyphs.DY[at])
	cos, sin := turn[0], turn[1]
	along, down := float64(x*cos)-float64(y*sin), float64(x*sin)+float64(y*cos)
	return down < -line && (cos < -0.999 || along <= 0) || along < -line && math.Abs(down) < level
}

func (p *glyphMapPage) matrix(at int) (matrix [4]float64, ok bool) {
	values, _ := p.Matrices[strconv.Itoa(at+1)].([]any)
	if len(values) < len(matrix) {
		return matrix, false
	}
	for index := range matrix {
		if matrix[index], ok = values[index].(float64); !ok {
			return matrix, false
		}
	}
	return matrix, true
}
