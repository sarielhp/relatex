package typstsource

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/typstsource/markup"
)

// In papers6/0519, X is the tenth table in the Roman series IX, X, XI.
func TestTableNumberContinuesRomanSequence(t *testing.T) {
	checkTableX(t, [4]string{"IX", "X", "XI", "XII"}, "10")
}

// W establishes alphabetic numbering. The change to Arabic later in the same
// proof must not affect the earlier X, even though X itself needs no mode change.
func TestNestedTableKeepsItsNumberingBeforeModeChange(t *testing.T) {
	checkTableX(t, [4]string{"W", "X", "7", "8"}, "24")
}

func checkTableX(t *testing.T, numbers [4]string, ordinal string) {
	t.Helper()
	table := func(id string) map[string]any {
		return map[string]any{"id": id, "type": "table_float", "children": []any{id + "-caption"}}
	}
	proof := map[string]any{"id": "proof", "type": "proof", "children": []any{"head", "target", "next"}}
	ref := map[string]any{"type": "reference", "label": "tab14", "target": "target", "text": "X"}
	top := []map[string]any{table("prior"), proof, table("outside"), {"id": "ref", "type": "paragraph",
		"content": []any{text("See Table "), ref, text(".")}}}
	extra := []map[string]any{table("target"), table("next"),
		{"id": "head", "type": "paragraph", "content": []any{text("Proof. Compare the tables.")}}}
	ids := []string{"prior", "target", "next", "outside"}
	for i, id := range ids {
		extra = append(extra,
			map[string]any{"id": id + "-caption", "type": "float_caption", "children": []any{id + "-text"}},
			map[string]any{"id": id + "-text", "type": "paragraph", "content": []any{text("Table " + numbers[i] + ": " + id + ".")}})
	}
	source, placed := renderTest(t, testDocument(top, extra, map[string][2]string{"tab14": {"target", "X"}}))
	wantPlaced(t, placed, map[string]string{"tab14": markup.Element})
	if !strings.Contains(source, "@tab14") {
		t.Fatalf("missing native reference to tab14:\n%s", source)
	}

	typst, errTypst := exec.LookPath("typst")
	pdftotext, errText := exec.LookPath("pdftotext")
	if errTypst != nil || errText != nil {
		t.Skip("typst or pdftotext is not installed")
	}
	dir := t.TempDir()
	main := filepath.Join(dir, "main.typ")
	writeSupportTest(t, dir)
	markup.WriteFile(main, source+"\nOrdinal #context counter(figure.where(kind: table)).at(<tab14>).first().\n")
	if output, err := exec.Command(typst, "compile", "--ignore-system-fonts", main).CombinedOutput(); err != nil {
		t.Fatalf("typst compile: %v\n%s", err, output)
	}
	output, err := exec.Command(pdftotext, filepath.Join(dir, "main.pdf"), "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	printed := strings.Join(strings.Fields(string(output)), " ")
	t.Log(printed)
	wants := []string{"See Table X.", "Ordinal " + ordinal + "."}
	for i, id := range ids {
		wants = append(wants, "Table "+numbers[i]+": "+id+".")
	}
	for _, want := range wants {
		if !strings.Contains(printed, want) {
			t.Errorf("missing %q in compiled text", want)
		}
	}
}
