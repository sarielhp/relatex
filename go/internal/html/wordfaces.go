package html

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/fontmodel"
	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

var printedFaces = regexp.MustCompile(mathml.PrintedFace + `=["'](\S+) (\S+) (\S+?)["'][^>]*>([^<]*)`)

// wordFaceCSS draws the words of the page's formulas in the fonts of its running text (decision 227): the words of a face
// in the font most of the text in that face has, else in that of the upright text of the family, which the browser slants
// or emboldens. A page without such words has no rule of this.
func (p *Paper) wordFaceCSS() string {
	if p.doc == nil {
		return ""
	}
	wanted := map[string][]string{}
	for _, node := range p.doc.Nodes {
		if node == nil || node.MathML == nil {
			continue
		}
		for _, match := range printedFaces.FindAllStringSubmatch(*node.MathML, -1) {
			if mathml.HasAlphabetLetters(match[4]) {
				continue // the font of the formula has them (mathexport.wordFace)
			}
			classes := mathml.FaceClasses(match[1], match[2], match[3])
			wanted[strings.Join(classes, ".")] = classes
		}
	}
	if len(wanted) == 0 {
		return ""
	}
	families := p.textFaceFamilies()
	var css strings.Builder
	for _, key := range slices.Sorted(maps.Keys(wanted)) {
		css.WriteString(wordFaceRule(wanted[key], families))
	}
	return css.String()
}

// textFace is the font of the running text in one face: its family list and whether it is a linked file, one exact face.
type textFace struct {
	family string
	linked bool
}

func wordFaceRule(classes []string, families map[string]textFace) string {
	generic := classes[len(classes)-1]
	// A list of monospace alone would be set in the smaller size browsers give typewriter text.
	keyword := map[string]string{mathml.SerifWordsClass: "serif", mathml.SansWordsClass: "sans-serif", mathml.MonoWordsClass: `"Latin Modern Mono", monospace`}[generic]
	if keyword == "" {
		return ""
	}
	font, exact := families[strings.Join(classes, ".")]
	if !exact {
		font = textFace{family: keyword}
		if upright, ok := families[generic]; ok {
			font.family = upright.family
		}
	}
	synthesis := "weight style small-caps"
	if font.linked {
		synthesis = "none"
	}
	face := strings.Join(classes, ".")
	return "mtext." + face + ",mi." + face + "{font-family:" + font.family + ";font-synthesis:" + synthesis + "}"
}

// textFaceFamilies is the dominant font of the text in each face, by the classes a formula's words in that face have.
func (p *Paper) textFaceFamilies() map[string]textFace {
	counts, linked := map[string]map[string]int{}, map[string]bool{}
	for _, node := range p.doc.Nodes {
		if node == nil {
			continue
		}
		for _, span := range node.Content {
			p.tallyTextFace(span, counts, linked)
		}
	}
	families := map[string]textFace{}
	for key, own := range counts {
		if family := dominantFont(own); family != "" {
			families[key] = textFace{family: family, linked: linked[family]}
		}
	}
	return families
}

func (p *Paper) tallyTextFace(span *paperdoc.Span, counts map[string]map[string]int, linked map[string]bool) {
	if span == nil || span.Type != "text" || span.Script != nil || span.Style == nil || span.Text == nil {
		return
	}
	length := utf8.RuneCountInString(strings.TrimSpace(*span.Text))
	raw := span.Style.Map()
	decoded, ok := stylemodel.DecodeStyle(raw)
	if !ok || length == 0 {
		return
	}
	var series, shape string
	if span.Style.Series != nil && span.Style.Shape != nil {
		series, shape = *span.Style.Series, *span.Style.Shape
	}
	key := strings.Join(mathml.FaceClasses(decoded.Generic, series, shape), ".")
	family := p.resolvedFontFamily(span.Style)
	if family == "" {
		return
	}
	if counts[key] == nil {
		counts[key] = map[string]int{}
	}
	counts[key][family] += length
	if font := fontmodel.ForStyle(map[string]any{"fonts": p.doc.Extra["fonts"]}, raw); font != nil && truthy(font["file"]) {
		linked[family] = true
	}
}
