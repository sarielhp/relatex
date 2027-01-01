package epub

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/contrast"
)

// The package keeps the author's LaTeX colours (decision 099, amendment 2026-12-21) without
// knowing the reader's page. A box or cell keeps its fill together with the ink of the text on it.
// A coloured word on the reader's page keeps its hue at the lightness that reads at 4.5:1 on a
// white page and, as near to that as one colour can, on a near-black one. Black, white and greys are the reader's own text colour.

// readerPages are the lightest and the darkest page a reader is expected to paint.
const (
	whitePage = "#ffffff"
	darkPage  = "#121212"
)

// wordContrast is WCAG's text contrast, which a coloured word reaches on a white page. No colour
// reaches it on the near-black page too; the lightest one that does on white has 4.15:1 there.
const wordContrast = contrast.TextRatio

// greyRange is the largest difference between the channels of a colour that has no hue.
const greyRange = 0.03

// pdfBlack is the PDF's text paint: what the page's own ink means on an author's fill.
const pdfBlack = "#000000"

// canvasRulePattern finds the fill the page declares as its whole canvas, and canvasRulesPattern
// the rules that paint it or depend on it: the package never sets the reader's page.
var (
	canvasRulePattern  = regexp.MustCompile(`main, main \.theorem, main \.proof \{ background: var\(--fill-([0-9a-f]{6})\); \}`)
	canvasRulesPattern = regexp.MustCompile(`(?m)^(main, main \.theorem, main \.proof|main \.long-description summary) \{[^{}]*\}\n?`)
)

// palette is the page's light-theme colours as the package declares them.
type palette struct {
	canvas    string            // the fill the page paints as its whole canvas, "" for none
	variables []string          // the package's declarations
	fillInks  map[string]string // the inks on the fills, by variable name
}

// css is the package's declaration of the variables, "" for a document without colours.
func (p palette) css() string {
	if len(p.variables) == 0 {
		return ""
	}
	return ":root { " + strings.Join(p.variables, " ") + " }\n"
}

// authorColours reads the colours the page declares for its light theme: the inks and fills of
// the document.
func authorColours(css string) palette {
	colours := palette{fillInks: map[string]string{}}
	if match := canvasRulePattern.FindStringSubmatch(css); match != nil {
		colours.canvas = match[1]
	}
	for _, rule := range lightThemeRulePattern.FindAllStringSubmatch(css, -1) {
		for declaration := range strings.SplitSeq(rule[1], ";") {
			name, value, ok := strings.Cut(declaration, ":")
			name, value = strings.TrimSpace(name), strings.TrimSpace(value)
			if !ok {
				continue
			}
			if value, ok = readerValue(name, value, colours.canvas); ok {
				colours.variables = append(colours.variables, name+": "+value+";")
				colours.fillInks[name] = value
			}
		}
	}
	return colours
}

// readerValue is the package's value of one colour variable of the page, false when the text or
// ground it names is left to the reader.
func readerValue(name, value, canvas string) (string, bool) {
	if ground, ok := strings.CutPrefix(name, "--fill-"); ok {
		return value, ground != canvas
	}
	if ground, ok := strings.CutPrefix(name, "--ink-on-"); ok {
		// the page writes the theme's ink, which in the package is the reader's text colour
		return pdfBlack, ground != canvas
	}
	ink, ok := strings.CutPrefix(name, "--ink-")
	if !ok {
		return "", false
	}
	ink, ground, onFill := strings.Cut(ink, "-on-")
	if onFill && ground != canvas {
		return value, true
	}
	return readerShade("#" + ink)
}

// readerShade is an ink's hue at the lightest lightness that reads on a white page, the one that
// reads best on a near-black page too; false for an ink without a hue.
func readerShade(hex string) (string, bool) {
	ink, ok := contrast.Parse(hex)
	if !ok || slices.Max(ink[:])-slices.Min(ink[:]) <= greyRange {
		return "", false
	}
	white, _ := contrast.Parse(whitePage)
	dark, _ := contrast.Parse(darkPage)
	if contrast.Ratio(ink, white) >= wordContrast {
		// lighten past the white page's limit, to come back to it from above
		ink = contrast.Adjust(ink, []contrast.RGB{dark}, wordContrast, true)
	}
	return contrast.Adjust(ink, []contrast.RGB{white}, wordContrast, false).Hex(), true
}
