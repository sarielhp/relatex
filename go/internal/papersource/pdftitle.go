package papersource

import (
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/pdfpaint"
)

// applyPDFTitle records the ordinary PDF's document title on document unless the document types a title or the PDF title is missing or generic.
func applyPDFTitle(document *paperdoc.Document, title string) {
	if document == nil {
		return
	}
	normalised := strings.Join(strings.Fields(title), " ")
	if normalised == "" || pdfpaint.GenericDocumentTitle(normalised) {
		return
	}
	if record, ok := document.FrontmatterRecord(); ok {
		if typed, ok := record["title"].(string); ok && strings.TrimSpace(typed) != "" {
			return
		}
	}
	if document.Metadata == nil {
		document.Metadata = &paperdoc.Metadata{Status: new("unavailable")}
	}
	document.Metadata.PDFTitle = normalised
}

// recordPDFTitle applies the ordinary PDF's document title to document.
func (s *Source) recordPDFTitle(document *paperdoc.Document) {
	applyPDFTitle(document, pdfpaint.DocumentTitle(s.ordinaryPDF()))
}
