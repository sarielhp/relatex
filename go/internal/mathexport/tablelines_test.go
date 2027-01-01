package mathexport

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// linedRow is an array with lines, its cells' borders decided by hand (T, R, B and L for the sides), and whether its line
// is one to be heard. A small letter is a double line, behind the others, and one behind a colon a dashed one.
type linedRow struct {
	TeX        string            `json:"tex"`
	Attributes map[string]string `json:"attributes"`
	Borders    [][]string        `json:"borders"`
	Spoken     bool              `json:"spoken"`
}

func (r linedRow) mathml() string {
	var out strings.Builder
	out.WriteString(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mtable`)
	for name, value := range r.Attributes {
		out.WriteString(" " + name + `="` + value + `"`)
	}
	out.WriteString(">")
	for _, row := range r.Borders {
		out.WriteString("<mtr>" + strings.Repeat("<mtd><mi>x</mi></mtd>", len(row)) + "</mtr>")
	}
	return out.String() + "</mtable></math>"
}

func linedRows(t *testing.T) []linedRow {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "test", "fixtures", "table_lines.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []linedRow
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

func bordersOf(cell *Node) string {
	sides, double, dashed := "", "", ""
	for _, side := range [][2]string{{"T", "border-top:"}, {"R", "border-inline-end:"}, {"B", "border-bottom:"}, {"L", "border-inline-start:"}} {
		if strings.Contains(cell.Get("style"), side[1]+lineBorder) {
			sides += side[0]
		}
		if strings.Contains(cell.Get("style"), side[1]+doubleBorder) {
			double += strings.ToLower(side[0])
		}
		if strings.Contains(cell.Get("style"), side[1]+dashedBorder) {
			dashed += ":" + side[0]
		}
	}
	return sides + double + dashed
}

// TestLinesOfAnArray: the lines are borders on the page, and only one that divides a matrix stays for the voice. The
// check's own reading has the same table (test/math_table_lines_test.rb).
func TestLinesOfAnArray(t *testing.T) {
	for _, row := range linedRows(t) {
		table := ParseRaw(Project(ParsePaper(row.mathml()))).Descendants()[0]
		for index, line := range table.Elements() {
			for column, cell := range line.Elements() {
				if got := bordersOf(cell); got != row.Borders[index][column] {
					t.Errorf("%s: cell %d, %d has %q, want %q", row.TeX, index, column, got, row.Borders[index][column])
				}
			}
		}
		if spoken := table.Has("columnlines"); spoken != row.Spoken || table.Has("rowlines") && !spoken || table.Has("frame") {
			t.Errorf("%s: %s, want a line to be heard: %t", row.TeX, table, row.Spoken)
		}
		if doubled := regexp.MustCompile(`lines=.[a-z ]*double`); doubled.MatchString(table.String()) || doubled.MatchString(Embedded(row.mathml())) {
			t.Errorf("%s: MathML has no double line", row.TeX)
		}
		if embedded := strings.Contains(Embedded(row.mathml()), "columnlines"); embedded != row.Spoken {
			t.Errorf("%s: the PDF has a line to be heard: %t, want %t", row.TeX, embedded, row.Spoken)
		}
	}
}
