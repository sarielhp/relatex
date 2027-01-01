package synctexout

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
)

// tinyPDF is a one-page PDF without a cross-reference table (qpdf rebuilds it).
func tinyPDF(content, extra string) string {
	return fmt.Sprintf("%%PDF-1.5\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n"+
		"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n"+
		"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Contents 4 0 R %s >>\nendobj\n"+
		"4 0 obj\n<< /Length %d >>\nstream\n%s\nendstream\nendobj\ntrailer\n<< /Root 1 0 R /Size 5 >>\n%%%%EOF\n",
		extra, len(content), content)
}

func TestDifferenceNamesTheObjectAndLine(t *testing.T) {
	if command.Resolve("qpdf") == "" {
		t.Skip("qpdf not installed")
	}
	directory := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(directory, name)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	base := write("a.pdf", tinyPDF("/P <</MCID 0>> BDC (x) Tj EMC", ""))
	content := write("b.pdf", tinyPDF("/P <</MCID 1>> BDC (x) Tj EMC", ""))
	dictionary := write("c.pdf", tinyPDF("/P <</MCID 0>> BDC (x) Tj EMC", "/Rotate 90"))
	if got := Difference(base, content); !strings.HasPrefix(got, "page 1 of 1 differs: content stream, line ") ||
		!strings.Contains(got, "MCID 0") || !strings.Contains(got, "MCID 1") {
		t.Fatalf("content difference %q", got)
	}
	if got := Difference(base, dictionary); !strings.HasPrefix(got, "page 1 of 1 differs: page dictionary") ||
		!strings.Contains(got, "Rotate") {
		t.Fatalf("dictionary difference %q", got)
	}
	if got := Difference(base, base); !strings.HasPrefix(got, "the pages match") {
		t.Fatalf("same pages %q", got)
	}
}
