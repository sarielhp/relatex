package paperdoc

import "testing"

func TestMetadataPDFTitle(t *testing.T) {
	withoutTitle := (&Metadata{Status: new("unavailable")}).record()
	if _, ok := withoutTitle["pdf_title"]; ok {
		t.Fatalf("record() unexpectedly contains pdf_title: %v", withoutTitle["pdf_title"])
	}

	withTitle := (&Metadata{Status: new("unavailable"), PDFTitle: "T"}).record()
	if got := withTitle["pdf_title"]; got != "T" {
		t.Errorf("record()[pdf_title] = %v, want T", got)
	}
	if got := withTitle["status"]; got != "unavailable" {
		t.Errorf("record()[status] = %v, want unavailable", got)
	}

	partial := &Metadata{Status: new("partial"), SourcePageTotal: new("n1"), PDFTitle: "T"}
	if got := partial.record()["pdf_title"]; got != "T" {
		t.Errorf("partial record()[pdf_title] = %v, want T", got)
	}
	if !partial.ownsPageTotal("n1") {
		t.Error("ownsPageTotal(n1) = false, want true")
	}
}
