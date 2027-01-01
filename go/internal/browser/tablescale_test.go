package browser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/html"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

const (
	// scaledTable is the document of the case 20261221-table-scale-10pt, a table with a wide cell.
	scaledTable = "testdata/table-10pt.json"
	// cornerTable is the document of the case 20261221-table-corner-rules, a table with all its lines.
	cornerTable = "testdata/table-corners.json"
	// edgeTables is the document of the case 20261221-table-scroll-edge-rules.
	edgeTables = "testdata/table-edges.json"
)

// tablePage writes the reading page of a stored document with the changes given as old and new text.
func tablePage(t *testing.T, source string, changes ...string) (directory string, document map[string]any) {
	t.Helper()
	directory = localPageDirectory(t)
	text, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	document = decoded(t, string(text)).Plain()
	page := html.Render(document, repositoryRoot(t))
	for index := 0; index < len(changes); index += 2 {
		if !strings.Contains(page, changes[index]) {
			t.Fatalf("the page lacks %q", changes[index])
		}
		page = strings.ReplaceAll(page, changes[index], changes[index+1])
	}
	if err := os.WriteFile(filepath.Join(directory, "index.html"), []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	html.WriteImageFiles(repositoryRoot(t), document, directory)
	return directory, document
}

// A table column has the factor of its text (decision 076, amended 2026-12-21): in a 10 pt paper
// "Estimated variable" was 119 px of text in a 99 px box and ran into the next cell. It must fit at
// the default text size and when the reader enlarges it.
func TestNowrapCellsHoldTheirTextAtAnyTextSize(t *testing.T) {
	directory, _ := tablePage(t, scaledTable)
	const wide = `[...document.querySelectorAll('main [data-cell-content]')]
		.filter(e => getComputedStyle(e).whiteSpace === 'nowrap' && e.scrollWidth > e.clientWidth)
		.map(e => e.textContent + ' ' + e.scrollWidth + ' > ' + e.clientWidth)`
	results, _, err := withPage(directory, func(browser *connection) []any {
		browser.goTo(pageURL("index.html"))
		check := &checker{browser: browser}
		read := func(size string) any {
			return ojson.Plain(check.evaluateJSON(`(document.documentElement.style.fontSize = '` + size + `', ` + wide + `)`))
		}
		cells := check.evaluateJSON(`document.querySelectorAll('main [data-cell-content]').length`)
		return []any{cells, read("16px"), read("32px")}
	})
	if err != nil {
		t.Fatal(err)
	}
	if results[0] != int64(6) {
		t.Fatalf("cells %v, want 6", results[0])
	}
	for index, size := range []string{"16px", "32px"} {
		if overflowing := asListVal(results[index+1]); len(overflowing) > 0 {
			t.Errorf("at a root text size of %s cells overflow: %v", size, overflowing)
		}
	}
}

// The check wants the scaled geometry to a layout unit: the old TeX pixels, a column two units off
// a hairline scaled with the text, and a vertical rule that stops short of a corner or runs past it
// are each refused.
func TestTableCheckWantsTheScaledGeometry(t *testing.T) {
	const column, hairline = `style="width:4.5224609375rem"`, `height:0.5313326976961396px`
	const upright = `top:0.0%;height:100.0%`
	for _, test := range []struct{ name, document, old, changed, want string }{
		{"corners as written", cornerTable, upright, upright, ""},
		{"upright line that stops short", cornerTable, upright, `top:0.0%;height:98.0%`, "Browser changed rich table height"},
		{"as written", scaledTable, column, column, ""},
		{"TeX pixels", scaledTable, column, `style="width:60.075000px"`, "Browser changed rich table width"},
		{"two units off", scaledTable, column, `style="width:4.5244140625rem"`, "Browser changed rich table width"},
		{"scaled hairline", scaledTable, hairline, "height:0.0399994rem", "Browser changed rich table height"},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory, document := tablePage(t, test.document, test.old, test.changed)
			_, _, err := CheckPaper(repositoryRoot(t), directory, document)
			if test.want == "" && err != nil || test.want != "" && (err == nil || !strings.Contains(err.Error(), test.want)) {
				t.Errorf("check says %v, want %q", err, test.want)
			}
		})
	}
}

// A picture in a table cell scales with the table; its style is what the HTML writes.
func TestCellImageScalesWithTheTable(t *testing.T) {
	span := readImageSpan(map[string]any{"width_sp": int64(655_360), "height_sp": int64(327_680), "depth_sp": int64(65_536), "placement": map[string]any{}})
	span.inCell = true
	want := "width:1rem;height:0.5rem;vertical-align:-0.099609375rem"
	if got := imageStyle(span, stylemodel.DefaultBase); got != want {
		t.Fatalf("style %q, want %q", got, want)
	}
	validateImageSize(readImage(map[string]any{"style": want, "width": 16.0, "height": 8.0, "rem": 16.0}), span, stylemodel.DefaultBase)
	defer expectPanicValue(t, stagefail.Failure{Message: "Browser changed image display geometry"})
	validateImageSize(readImage(map[string]any{"style": want, "width": 13.28, "height": 8.0, "rem": 16.0}), span, stylemodel.DefaultBase)
}
