package mathexport

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The signs that TeX prints three times to make them bold, decided by hand for each formula (test/fixtures/struck_bold.json). The
// Ruby check's own reading has the same table (test/math_struck_bold_test.rb).
func TestStruckSigns(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "test", "fixtures", "struck_bold.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		TeX    string   `json:"tex"`
		MathML string   `json:"mathml"`
		Signs  []string `json:"signs"`
		Styled int      `json:"styled"`
		Alt    string   `json:"alt"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		root := ParsePaper(row.MathML)
		joinStruck(root)
		var signs []string
		for _, node := range root.Descendants() {
			if slices.Contains(tokens, node.Name) {
				signs = append(signs, tokenString(node))
			}
		}
		if !slices.Equal(signs, row.Signs) {
			t.Errorf("%s has %q, want %q", row.TeX, signs, row.Signs)
		}
		if styled := strings.Count(root.String(), "font-weight:bold"); styled != row.Styled {
			t.Errorf("%s has %d signs bold by style, want %d", row.TeX, styled, row.Styled)
		}
		if got := AltText(ParsePaper(row.MathML)); row.Alt != "" && got != row.Alt {
			t.Errorf("%s is %q, want %q", row.TeX, got, row.Alt)
		}
		if embedded := ParseRaw(Embedded(row.MathML)); row.Alt != "" && strings.Contains(embedded.String(), "voffset=\"0.3") {
			t.Errorf("%s: the PDF has the copies: %s", row.TeX, embedded)
		}
	}
}
