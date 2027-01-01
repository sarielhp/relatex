package mathexport

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The scripts that stay on their empty boxes, decided by hand for each formula (test/fixtures/prescripts.json). The Ruby check's own
// reading has the same table (test/math_prescripts_test.rb).
func TestPrescriptsOfTheHandWrittenTable(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "test", "fixtures", "prescripts.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		TeX        string `json:"tex"`
		Prescripts int    `json:"prescripts"`
		MathML     string `json:"mathml"`
		// The linear form, where the table says it.
		Linear string `json:"linear"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		root := ParsePaper(row.MathML)
		cleanSpeech(root)
		found := 0
		for _, node := range root.Descendants() {
			if emptyBaseScript(node) {
				found++
			}
		}
		if found != row.Prescripts {
			t.Errorf("%s has %d prescripts, want %d: %s", row.TeX, found, row.Prescripts, root)
		}
		if got := AltText(ParsePaper(row.MathML)); row.Linear != "" && got != row.Linear {
			t.Errorf("%s is %q, want %q", row.TeX, got, row.Linear)
		}
	}
}
