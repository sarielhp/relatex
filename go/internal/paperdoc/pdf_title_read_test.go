package paperdoc

import "testing"

func TestFromMapMetadataPDFTitle(t *testing.T) {
	withTitle := FromMap(map[string]any{"metadata": map[string]any{"status": "unavailable", "pdf_title": "T"}})
	if withTitle.Metadata.PDFTitle != "T" {
		t.Fatalf("PDFTitle = %q, want %q", withTitle.Metadata.PDFTitle, "T")
	}
	if _, ok := withTitle.Metadata.Extra["pdf_title"]; ok {
		t.Fatal("Extra contains pdf_title")
	}
	withoutTitle := FromMap(map[string]any{"metadata": map[string]any{"status": "unavailable"}})
	if withoutTitle.Metadata.PDFTitle != "" {
		t.Fatalf("PDFTitle = %q, want empty", withoutTitle.Metadata.PDFTitle)
	}
}
