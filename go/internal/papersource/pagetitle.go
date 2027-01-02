package papersource

import (
	"fmt"
	"html"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// pageTitle is the name of a page whose document types no title, and where it came from.
type pageTitle struct{ text, source string }

// titleSources says in a diagnostic where an undeclared title came from.
var titleSources = map[string]string{
	"pdf":       "the PDF's document title",
	"heading":   "the main file's name and first heading",
	"main_file": "the main file's name",
}

// recordPageTitle names a document that types no title: the title TeX set in the title role, else the PDF's
// own title (applyPDFTitle ran before), else the first heading, else the main file's name.
func (s *Source) recordPageTitle(document *paperdoc.Document) {
	if document == nil || typedTitle(document) != "" {
		return
	}
	title := chooseTitle(document, s.declaredTitle, s.main)
	if title.text == "" {
		return
	}
	if document.Metadata == nil {
		document.Metadata = &paperdoc.Metadata{Status: new("unavailable")}
	}
	if document.Metadata.Extra == nil {
		document.Metadata.Extra = map[string]any{}
	}
	document.Metadata.Extra[paperdoc.TitleFallbackKey] = map[string]any{"text": title.text, "source": title.source}
	if from := titleSources[title.source]; from != "" && s.diagnostics != nil {
		s.diagnostics.Add("title.derived", fmt.Sprintf("no title is declared: the page is named from %s, %q", from, title.text), nil)
	}
}

func typedTitle(document *paperdoc.Document) string {
	record, ok := document.FrontmatterRecord()
	if !ok {
		return ""
	}
	title, _ := record["title"].(string)
	return strings.TrimSpace(title)
}

func chooseTitle(document *paperdoc.Document, declared, main string) pageTitle {
	if text := strings.Join(strings.Fields(declared), " "); text != "" {
		return pageTitle{text, "declared"}
	}
	if document.Metadata != nil && document.Metadata.PDFTitle != "" {
		return pageTitle{document.Metadata.PDFTitle, "pdf"}
	}
	name := ""
	if main != "" {
		name = filepath.Base(main)
	}
	if text := firstHeading(document); text != "" {
		if name != "" {
			text = name + ": " + text
		}
		return pageTitle{text, "heading"}
	}
	if name == "" {
		return pageTitle{}
	}
	return pageTitle{name, "main_file"}
}

// headingNumber is the number a heading opens with: digits, or a roman numeral with its period.
var headingNumber = regexp.MustCompile(`^(?:[0-9]+(?:\.[0-9]+)*\.?|[IVX]+\.) +`)

// genericHeading is a heading that says nothing about its document, its number taken off.
var genericHeading = regexp.MustCompile(`(?i)^(?:introduction|contents|abstract|references|appendix(?: [a-z0-9]+)?|chapter [0-9ivx]+)\.?$`)

// firstHeading is the words of the first heading that says something, a formula as its linear reading.
func firstHeading(document *paperdoc.Document) string {
	for _, id := range document.BlockOrder {
		node := document.Nodes[id]
		if node == nil || node.Type != "heading" {
			continue
		}
		var text strings.Builder
		for _, span := range slices.DeleteFunc(slices.Clone(node.Content), func(s *paperdoc.Span) bool { return s == nil }) {
			text.WriteString(headingSpanText(document, span))
		}
		words := headingNumber.ReplaceAllString(paperdoc.HeadingAloud(strings.Join(strings.Fields(text.String()), " ")), "")
		if words != "" && !genericHeading.MatchString(words) {
			return words
		}
	}
	return ""
}

func headingSpanText(document *paperdoc.Document, span *paperdoc.Span) string {
	if span.Text != nil {
		return *span.Text
	}
	if span.Type != "math" || span.Node == nil {
		return ""
	}
	formula := document.Nodes[*span.Node]
	if formula == nil || formula.MathML == nil {
		return ""
	}
	return formulaWords(*formula.MathML)
}

var (
	// unseen is what a formula holds that does not show: its TeX annotation and its tags.
	unseen = regexp.MustCompile(`(?s)<annotation[ >].*?</annotation>|<[^>]*>`)
	// invisibleOperators are U+2061 to U+2064 (function application, invisible times).
	invisibleOperators = strings.NewReplacer("\u2061", "", "\u2062", "", "\u2063", "", "\u2064", "")
)

// formulaWords is a formula's characters in reading order, a mathematical letter as the plain one.
func formulaWords(mathML string) string {
	shown := html.UnescapeString(unseen.ReplaceAllString(mathML, ""))
	return norm.NFKC.String(invisibleOperators.Replace(strings.Join(strings.Fields(shown), "")))
}
