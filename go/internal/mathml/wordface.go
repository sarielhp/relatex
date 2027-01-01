package mathml

import (
	"slices"
	"strings"
)

// PrintedFace is the attribute the collector gives the words of a formula that TeX printed in another face than Computer
// Modern's upright serif (decision 227): "generic series shape", as in "serif bx it".
const PrintedFace = "data-relatex-face"

// SerifWordsClass, SansWordsClass and MonoWordsClass mark the words of a formula set in the paper's serif, sans-serif or
// typewriter text face: the page gives each the font of its running text of that face.
const (
	SerifWordsClass = "words-serif"
	SansWordsClass  = "words-sans"
	MonoWordsClass  = "words-mono"
)

var (
	italicShapes    = []string{"it", "sl", "scit", "scsl", "fic"}
	smallCapsShapes = []string{"sc", "scit", "scsl", "fsc", "fic"}
)

// FaceClasses are the classes of words in a face, given by its NFSS generic family, series and shape.
func FaceClasses(generic, series, shape string) []string {
	classes := []string{}
	if strings.Contains(series, "b") {
		classes = append(classes, BoldClass)
	}
	if slices.Contains(italicShapes, shape) {
		classes = append(classes, ItalicClass)
	}
	if slices.Contains(smallCapsShapes, shape) {
		classes = append(classes, SmallCapsClass)
	}
	switch generic {
	case "serif":
		classes = append(classes, SerifWordsClass)
	case "sans-serif":
		classes = append(classes, SansWordsClass)
	case "monospace":
		classes = append(classes, MonoWordsClass)
	}
	return classes
}
