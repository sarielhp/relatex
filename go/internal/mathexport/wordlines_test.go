package mathexport

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The lines of a \parbox in a formula: a space where TeX broke the line, none inside a word (test/fixtures/word_lines.json). The Ruby
// check's own reading has the same table (test/math_word_lines_test.rb).
func TestLinesOfWordsKeepTheirSpace(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "test", "fixtures", "word_lines.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct{ TeX, MathML, Linear string }
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if got := AltText(ParsePaper(row.MathML)); got != row.Linear {
			t.Errorf("%s reads %q, want %q", row.TeX, got, row.Linear)
		}
	}
}
