package mathexport

import (
	"os"
	"path/filepath"

	"github.com/sarielhp/relatex/internal/stagefail"
)

// The page sets its formulas in Latin Modern Math and brings the font with it (decision 079, open work): without it a reader's browser
// takes the math font of its system, whose signs have other widths and sizes than those the page's rules count with (brackets, roots,
// integrals, letters that lean).

// FormulaFile is the font's file name in fonts/ beside the page: the original file, linked.
const FormulaFile = "latinmodern-math.otf"

const formulaFamily = "Latin Modern Math"

// HasFormulas is whether the document has a formula.
func HasFormulas(document map[string]any) bool {
	nodes, ok := document["nodes"].(map[string]any)
	if !ok {
		stagefail.LookupFail("nodes")
	}
	for _, value := range nodes {
		if node, isMap := value.(map[string]any); isMap && node["type"] == "math" {
			return true
		}
	}
	return false
}

// PageFonts are the files of fonts/ the page's own rules name, besides the paper's fonts.
func PageFonts(document map[string]any) []string {
	var names []string
	if HasFormulas(document) {
		names = append(names, FormulaFile)
	}
	if AccentFontUsed(document) {
		names = append(names, AccentFile, NarrowFile)
	}
	if RoundhandUsed(document) {
		names = append(names, RoundhandFile)
	}
	if OtherSignsUsed(document) {
		names = append(names, SignsFile)
	}
	return names
}

// PageFontsCSS are the faces of PageFonts. root is the repository root.
func PageFontsCSS(document map[string]any, root string) string {
	face := ""
	if HasFormulas(document) {
		face = "/* Latin Modern Math, GUST e-foundry, GUST Font License: https://www.gust.org.pl/fonts/licenses */\n" +
			fontFace(formulaFamily, FormulaFile)
	}
	if RoundhandUsed(document) {
		face += "/* Derived from New Computer Modern Math; renamed " + RoundhandFamily + ". GUST Font License: https://www.gust.org.pl/fonts/licenses */\n" +
			fontFace(RoundhandFamily, RoundhandFile)
	}
	if OtherSignsUsed(document) {
		face += otherSignsCSS()
	}
	return face + AccentFontCSS(document, root)
}

// WritePageFonts writes PageFonts into directory/fonts.
func WritePageFonts(document map[string]any, directory, root string) {
	WriteAccentFont(document, directory, root)
	if !HasFormulas(document) {
		return
	}
	folder := filepath.Join(directory, "fonts")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		fail("%v", err)
	}
	resource := accentResourceFor(root)
	files := map[string][]byte{FormulaFile: resource.formula}
	if RoundhandUsed(document) {
		files[RoundhandFile] = resource.script
	}
	if OtherSignsUsed(document) {
		files[SignsFile] = otherSignsFont(root)
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(folder, name), data, 0o644); err != nil {
			fail("%v", err)
		}
	}
}
