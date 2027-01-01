package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// TestApplyPDFTitle verifies ordinary PDF title recording and precedence.
func TestApplyPDFTitle(t *testing.T) {
	t.Run("normalises title", func(t *testing.T) {
		document := &paperdoc.Document{}
		applyPDFTitle(document, "  On the  Sorting of X ")
		if document.Metadata == nil {
			t.Fatal("Metadata is nil")
		}
		if got := document.Metadata.PDFTitle; got != "On the Sorting of X" {
			t.Fatalf("PDFTitle = %q, want %q", got, "On the Sorting of X")
		}
	})

	t.Run("ignores empty and generic titles", func(t *testing.T) {
		for _, title := range []string{"Untitled", "main.tex", ""} {
			document := &paperdoc.Document{}
			applyPDFTitle(document, title)
			if document.Metadata != nil && document.Metadata.PDFTitle != "" {
				t.Errorf("applyPDFTitle(%q) set PDFTitle to %q, want no PDF title", title, document.Metadata.PDFTitle)
			}
		}
	})

	t.Run("typed frontmatter title wins", func(t *testing.T) {
		document := &paperdoc.Document{
			Extra: map[string]any{
				"frontmatter": map[string]any{"title": "Typed"},
			},
		}
		applyPDFTitle(document, "Other")
		if document.Metadata != nil && document.Metadata.PDFTitle != "" {
			t.Fatalf("PDFTitle = %q, want empty", document.Metadata.PDFTitle)
		}
	})

	t.Run("blank frontmatter title does not win", func(t *testing.T) {
		document := &paperdoc.Document{
			Extra: map[string]any{
				"frontmatter": map[string]any{"title": " "},
			},
		}
		applyPDFTitle(document, "Other")
		if document.Metadata == nil {
			t.Fatal("Metadata is nil")
		}
		if got := document.Metadata.PDFTitle; got != "Other" {
			t.Fatalf("PDFTitle = %q, want %q", got, "Other")
		}
	})

	t.Run("preserves existing metadata status", func(t *testing.T) {
		document := &paperdoc.Document{
			Metadata: &paperdoc.Metadata{Status: new("partial")},
		}
		applyPDFTitle(document, "Other")
		if document.Metadata == nil || document.Metadata.Status == nil {
			t.Fatal("Status is nil")
		}
		if got := *document.Metadata.Status; got != "partial" {
			t.Fatalf("Status = %q, want %q", got, "partial")
		}
		if got := document.Metadata.PDFTitle; got != "Other" {
			t.Fatalf("PDFTitle = %q, want %q", got, "Other")
		}
	})
}
