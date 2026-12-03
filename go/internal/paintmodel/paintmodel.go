// Package paintmodel is the document model's paint proofs (decision 102): the shape of the
// native text paint proof document.json holds (PDFTextPaint.validate!), whether the document
// keeps PDF media, the text colours its spans carry, and the table paint proof
// (PDFTablePaint.validate!, PDFRichTablePaint with its font bindings, ToUnicode maps and text
// precision model). The core (pdfpaint) captures the proofs from the PDF with the same
// precision model; the model's readers check and read them here.
package paintmodel

import "regexp"

func sameKeys(m map[string]any, names []string) bool {
	if len(m) != len(names) {
		return false
	}
	for _, name := range names {
		if _, ok := m[name]; !ok {
			return false
		}
	}
	return true
}

// The text paint proof of PDFTextPaint: a bounded native paint profile. Unsupported ink is
// rejected, never recolored.
const (
	// TextVersion is the schema of a proof that also covers PDF media groups.
	TextVersion = "text-paint-2"
	// MediaGroupProfile is the paint profile of the PDF media groups.
	MediaGroupProfile = "bounded-normal-pdf-media-1"
	// Color is the colour the proof records for natively painted text.
	Color = "rgb(0, 0, 0)"
)

// Backdrop is one faint-ink backdrop entry of a text paint proof (decision 113).
type Backdrop struct {
	Ink  string
	Fill string
	Text string
}

var (
	textFields = []string{"status", "pdf_sha256", "helper_sha256", "trace_sha256", "pages", "glyphs", "color"}
	digest     = regexp.MustCompile(`\A[0-9a-f]{64}\z`)
	// InkPattern is one #rrggbb fill.
	InkPattern = regexp.MustCompile(`\A#[0-9a-f]{6}\z`)
)

func truthy(value any) bool { return value != nil && value != false }

func isDigest(text string) bool { return digest.MatchString(text) }

func validCanvasColor(text string) bool { return InkPattern.MatchString(text) && text != "#ffffff" }

// validBackdrops: the fills the PDF paints behind faint inks' text (decision 113), each an ink, a
// fill other than the paper's white and the ink's text there, sorted by ink and fill.
func validBackdrops(list []Backdrop) bool {
	if len(list) == 0 {
		return false
	}
	previous := ""
	for _, entry := range list {
		if !InkPattern.MatchString(entry.Ink) || !InkPattern.MatchString(entry.Fill) || entry.Fill == "#ffffff" ||
			entry.Text == "" || entry.Ink+entry.Fill <= previous {
			return false
		}
		previous = entry.Ink + entry.Fill
	}
	return true
}

// validInks: a sorted list of distinct, non-black #rrggbb fills.
func validInks(list []string) bool {
	if len(list) == 0 {
		return false
	}
	previous := ""
	for _, text := range list {
		if !InkPattern.MatchString(text) || text == "#000000" || text <= previous {
			return false
		}
		previous = text
	}
	return true
}
