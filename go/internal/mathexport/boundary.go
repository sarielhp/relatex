package mathexport

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/sarielhp/relatex/internal/mathintent"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// Stage failure propagation, Ruby-compatible string/number helpers, and map adapters for callers not yet on typed structs.

func fail(format string, args ...any) { stagefail.Fail(format, args...) }

func lookupFail(message string) { panic(stagefail.Failure{Message: message, Lookup: true}) }

func stripText(s string) string { return strings.Trim(s, " \t\n\v\f\r\x00") }

func formatG(value float64, precision int) string { return rubynum.FormatG(value, precision) }

// recoverLocation prefixes a non-lookup Failure raised inside render with prefix().
func recoverLocation(prefix func() string) {
	recovered := recover()
	if recovered == nil {
		return
	}
	failure, ok := recovered.(stagefail.Failure)
	if !ok || failure.Lookup {
		panic(recovered)
	}
	panic(stagefail.Failure{Message: prefix() + ": " + failure.Message})
}

// WriteAccentFont writes the accent fonts into directory/fonts when the document's formulas use
// the accent font, beside the page whose stylesheet links it. root is the repository root.
func WriteAccentFont(document map[string]any, directory, root string) {
	if !AccentFontUsed(document) {
		return
	}
	resource := accentResourceFor(root)
	folder := filepath.Join(directory, "fonts")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		fail("%v", err)
	}
	for name, data := range map[string][]byte{AccentFile: resource.font, NarrowFile: resource.narrow} {
		if err := os.WriteFile(filepath.Join(folder, name), data, 0o644); err != nil {
			fail("%v", err)
		}
	}
}

// AccentFontUsed is MathAccentFont.used?: a formula stretches a mark over or under a base.
func AccentFontUsed(document map[string]any) bool {
	rawNodes, ok := document["nodes"]
	if !ok {
		stagefail.LookupFail("nodes")
	}
	nodes, ok := rawNodes.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", rawNodes)
	}
	for _, value := range nodes {
		node, isMap := value.(map[string]any)
		if !isMap {
			stagefail.Fail("expected an object, got %T", value)
		}
		if node["type"] != "math" {
			continue
		}
		rawMath, has := node["mathml"]
		if !has {
			stagefail.LookupFail("mathml")
		}
		mathml, isStr := rawMath.(string)
		if !isStr {
			stagefail.Fail("expected a string, got %T", rawMath)
		}
		if hasStretchedMark(mathml) {
			return true
		}
	}
	return false
}

// AccentFontCSS is MathAccentFont.css. root is the repository root.
func AccentFontCSS(document map[string]any, root string) string {
	if AccentFontUsed(document) {
		return AccentFace(root)
	}
	return ""
}

func nodeStringPair(node map[string]any, section, first, second string) (string, string, bool) {
	part, ok := node[section].(map[string]any)
	if !ok {
		return "", "", false
	}
	a, _ := part[first].(string)
	b, _ := part[second].(string)
	return a, b, true
}

// AuthorTeX is a math node's TeX as its author wrote it, for its annotation: only a verified
// cut (decision 064: typeset again, it gives the same MathML), as Markdown ships it (no
// comments, labels or blank lines); "" otherwise. Without --author-math every formula is
// unavailable and has none.
func AuthorTeX(node map[string]any) string {
	status, text, ok := nodeStringPair(node, "tex", "status", "text")
	if !ok {
		return ""
	}
	return AuthorTeXOf(status, text)
}

// FormulaTeX is a math node's TeX written from its MathML, when the round trip proved it
// (decision 141): typeset again with amsmath, amssymb and bm alone, it gives the same MathML. An
// alignment comes with its environment; "" when the node has none.
func FormulaTeX(node map[string]any) string {
	text, environment, ok := nodeStringPair(node, "formula_tex", "text", "environment")
	if !ok {
		return ""
	}
	return FormulaTeXOf(text, environment)
}

// AnnotationTeX is a math node's TeX annotation: the author's verified TeX, which wins where
// present, else the formula TeX; "" when it has neither.
func AnnotationTeX(node map[string]any) string {
	if tex := AuthorTeX(node); tex != "" {
		return tex
	}
	return FormulaTeX(node)
}

// ProjectFormula is ProjectAnnotated for a math node of the document: its AnnotationTeX as the
// annotation and the intent the author's own TeX states, read with the paper's macros. The author's speech
// hints (decision 122) are given either in the document's math_speech, read by MacrosOf, or by
// speech.
func ProjectFormula(root *Node, node map[string]any, macros mathintent.Macros, speech ...mathintent.Speech) string {
	return ProjectFormulaTyped(root, AuthorTeX(node), AnnotationTeX(node), macros, speech...)
}

// ProjectPage is ProjectFormula as the page draws it: fences of ordinary height are not stretchy (a
// browser draws a stretchy fence padded; see softFences), and the numbers of alignments at the right
// margin where the PDF prints them (labelsRight).
func ProjectPage(root *Node, node map[string]any, macros mathintent.Macros) string {
	return ProjectPageTyped(root, AuthorTeX(node), AnnotationTeX(node), macros)
}
