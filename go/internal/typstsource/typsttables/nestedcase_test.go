package typsttables

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The reproduction case's beamer frame (outer tabular holding a Fitch proof)
// fits one page and prints its title and last row.
func TestCaseBeamerNestedTableFitsOnePage(t *testing.T) {
	if testing.Short() {
		t.Skip("a real TeX conversion and Typst compile: the full gate runs it")
	}
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(root, "build", "relatex")
	if _, err = os.Stat(binary); err != nil {
		t.Skip("build/relatex not built")
	}
	for _, tool := range []string{"lualatex", "typst", "pdfinfo", "pdftotext"} {
		if _, err = exec.LookPath(tool); err != nil {
			t.Skipf("%s not installed", tool)
		}
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	source := filepath.Join(root, "test", "cases", "20261217-beamer-nested-table-fit", "case.tex")
	if msg, convErr := exec.Command(binary, "convert", source, "--typst", "--no-cache", "-o", out).CombinedOutput(); convErr != nil {
		t.Fatalf("convert case: %v\n%s", convErr, msg)
	}
	pdf := filepath.Join(dir, "main.pdf")
	if msg, compileErr := exec.Command("typst", "compile", "--ignore-system-fonts", filepath.Join(out, "typst", "main.typ"), pdf).CombinedOutput(); compileErr != nil {
		t.Fatalf("typst compile: %v\n%s", compileErr, msg)
	}
	info, err := exec.Command("pdfinfo", pdf).CombinedOutput()
	if err != nil || !regexp.MustCompile(`(?m)^Pages:\s+1$`).Match(info) {
		t.Fatalf("case frame is not one page: %v\n%s", err, info)
	}
	text, err := exec.Command("pdftotext", "-f", "1", "-l", "1", "-layout", pdf, "-").CombinedOutput()
	flat := strings.ReplaceAll(string(text), " ", "")
	if err != nil || !strings.Contains(flat, "Nestedtablefit") || !strings.Contains(flat, "dischargedAssumption") {
		t.Fatalf("compiled first page is blank or lacks its content: %v\n%s", err, text)
	}
}
