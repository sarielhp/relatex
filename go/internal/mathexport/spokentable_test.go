package mathexport

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The names of formulas, written by hand from their TeX (test/fixtures/formula_words.json; its MathML is what
// the collector records for it). A formula without words must keep its linear form. The Ruby check's own
// reading has the same table (test/math_speech_name_test.rb), which neither reading was made from.
func TestSpokenNameOfTheHandWrittenTable(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "test", "fixtures", "formula_words.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		TeX    string  `json:"tex"`
		Words  *string `json:"words"`
		MathML string  `json:"mathml"`
		// The linear forms of a formula without words, where the table says them.
		Linear, English string
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		want := ""
		if row.Words != nil {
			want = *row.Words
		}
		if got, ok := SpokenName(ParsePaper(row.MathML), "", nil, nil, PaperLetters{}); got != want || ok != (row.Words != nil) {
			t.Errorf("%s reads %q, want %q", row.TeX, got, want)
		}
		if row.Linear == "" {
			continue
		}
		if got := AltText(ParsePaper(row.MathML)); got != row.Linear {
			t.Errorf("%s is %q, want %q", row.TeX, got, row.Linear)
		}
		if got := EnglishAltText(ParsePaper(row.MathML)); got != row.English {
			t.Errorf("%s is in English %q, want %q", row.TeX, got, row.English)
		}
	}
}
