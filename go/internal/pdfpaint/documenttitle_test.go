package pdfpaint

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
)

func TestGenericDocumentTitle(t *testing.T) {
	tests := []struct {
		title string
		want  bool
	}{
		{"", true},
		{"   ", true},
		{"---", true},
		{"Untitled", true},
		{"untitled  document", true},
		{"Reading copy", true},
		{"main", true},
		{"Microsoft Word - draft.doc", true},
		{"paper.tex", true},
		{"thesis_final", true},
		{"/tmp/x/y", true},
		{"dvi.dvi", true},
		{"On the Complexity of Sorting", false},
		{"A Note on x_1 and y_2", false},
		{"Main results of the theory", false},
		{"2026", false},
	}
	for _, tt := range tests {
		if got := GenericDocumentTitle(tt.title); got != tt.want {
			t.Errorf("GenericDocumentTitle(%q) = %v, want %v", tt.title, got, tt.want)
		}
	}
}

func TestDocumentTitle(t *testing.T) {
	if command.Resolve("qpdf") == "" {
		t.Skip("qpdf not available")
	}
	pdf := "%PDF-1.4\n1 0 obj\n<</Type/Catalog/Pages 2 0 R>>\nendobj\n2 0 obj\n<</Type/Pages/Kids[3 0 R]/Count 1>>\nendobj\n3 0 obj\n<</Type/Page/Parent 2 0 R/MediaBox[0 0 10 10]>>\nendobj\n4 0 obj\n<</Title(A Metadata  Title)>>\nendobj\ntrailer\n<</Root 1 0 R/Info 4 0 R/Size 5>>\n%%EOF\n"
	path := filepath.Join(t.TempDir(), "t.pdf")
	if err := os.WriteFile(path, []byte(pdf), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := DocumentTitle(path); got != "A Metadata Title" {
		t.Errorf("DocumentTitle(%q) = %q, want %q", path, got, "A Metadata Title")
	}
	if got := DocumentTitle(filepath.Join(t.TempDir(), "missing.pdf")); got != "" {
		t.Errorf("DocumentTitle(missing path) = %q, want %q", got, "")
	}
}
