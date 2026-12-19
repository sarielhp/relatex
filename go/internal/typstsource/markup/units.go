package markup

import (
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	// Imported as strtext: comparableText's parameter is named text.
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// CellAlignments maps a LaTeX column alignment letter to its Typst alignment.
var CellAlignments = map[string]string{"l": "left", "c": "center", "r": "right", "d": "right"}

// BoldHead matches a bold run-in head (a word and its title at the end of a paragraph).
var BoldHead = regexp.MustCompile(`\A[ \t\n\v\f\r]*(\p{L}+\.?)[ \t\n\v\f\r]+([\p{L}\p{N}][\p{L}\p{N}.]*?)[ \t\n\v\f\r]*\z`)

// ItemLabel matches a list item label.
var ItemLabel = regexp.MustCompile(`\A[ \t\n\v\f\r]*(\(?)([0-9ivxlcIVXLC]+|[a-zA-Z])([.)])?[ \t\n\v\f\r]+`)

// Bullet matches an unordered list bullet marker.
var Bullet = regexp.MustCompile(`\A[ \t\n\v\f\r]*[•·∙◦▪–\-*][ \t\n\v\f\r]+`)

// CaptionHead matches a caption head: its supplement, number and separator.
var CaptionHead = regexp.MustCompile(`\A[ \t\n\v\f\r]*(\p{L}+\.?)[ \t\n\v\f\r]+([\p{L}\p{N}][\p{L}\p{N}.]*?)[ \t\n\v\f\r]*([:.])[ \t\n\v\f\r]*`)

// ProofHead matches a proof head: "Proof" (or "Proof of ...") and its separator.
var ProofHead = regexp.MustCompile(`\A[ \t\n\v\f\r]*(Proof(?: of(?:[ \x00][^.:]*(?:\.[0-9][^.:]*)*)?)?)([.:])[ \t\n\v\f\r]*`)

// ProofEnd matches a proof end mark (QED).
var ProofEnd = regexp.MustCompile(`[ \t\n\v\f\r]*(?:□|∎|QED|\\\[QED\\\])([ \t\n\v\f\r\]]*)\z`)

// NonIdentifier matches characters a theorem identifier cannot keep.
var NonIdentifier = regexp.MustCompile(`[^a-z0-9]`)

// AlnumLabel is a parenthesised letter-and-number label "(A1)" opening an unordered item.
var AlnumLabel = regexp.MustCompile(`\A[ \t\n\v\f\r]*\([a-zA-Z][0-9]+\)[ \t\n\v\f\r]+`)

// Restated lists the theorem environments whose theorem restates another one.
var Restated = []string{"restatable", "document"}

// Reserved lists Typst keywords a theorem or name identifier cannot take.
var Reserved = []string{"align", "block", "box", "cite", "figure", "footnote", "heading", "image", "link", "list", "enum",
	"table", "terms", "text", "ref", "proof", "abstract", "bibitem", "math", "par", "emph", "strong", "raw", "quote",
	"outline", "title", "grid", "stack", "page", "place"}

// MaxKeptRows is a display height in rows (at most this many rows is shorter than about a
// third of a page, too short to need the break between rows LaTeX allows a
// long align: it is kept together (keepTogether). A taller display may break
// between its rows, as LaTeX's does.)
const MaxKeptRows = 10

// BlockSpans is a block's spans, table grids (nested ones too) flattened to their cells' spans.
func BlockSpans(node *paperdoc.Node) []*paperdoc.Span {
	return FlattenSpans(node.Content)
}

// FlattenSpans flattens table-grid spans in content, recursively, to their cells' spans.
func FlattenSpans(content []*paperdoc.Span) []*paperdoc.Span {
	spans := []*paperdoc.Span{}
	for _, span := range content {
		if span.Type != "table_grid" {
			spans = append(spans, span)
			continue
		}
		if span.Grid != nil {
			for _, cell := range span.Grid.Cells {
				spans = append(spans, FlattenSpans(cell.Content)...)
			}
		}
	}
	return spans
}

// ComparableText is text as printed names compare it: lowercased, letters and numbers only.
func ComparableText(text string) string {
	var builder strings.Builder
	for _, char := range strtext.Downcase(text) {
		if strtext.LetterOrNumber(char) {
			builder.WriteRune(char)
		}
	}
	return builder.String()
}

// DrawnRule reports whether span is a drawn rule: a rule with a positive width and height or depth.
func DrawnRule(span *paperdoc.Span) bool {
	if span == nil || span.Type != "rule" || span.Text != nil {
		return false
	}
	return span.WidthSP != nil && span.HeightSP != nil && span.DepthSP != nil &&
		*span.WidthSP > 0 && *span.HeightSP+*span.DepthSP > 0
}

// Element is a label placement in a pass: on a numbered element.
const Element = "element"
