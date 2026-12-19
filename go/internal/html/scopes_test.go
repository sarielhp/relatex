package html

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

// scopeFixture is a grid of test/fixtures/table_headers (tablelayout's header rule cases) as a
// table_grid span.
func scopeFixture(t *testing.T, name string) map[string]any {
	t.Helper()
	file, err := os.Open(filepath.Join("..", "..", "..", "test", "fixtures", "table_headers", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	value, err := canonjson.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	return tablefixture.Span("t-"+name, fetchMap(asMap(value), "grid"))
}

// A classic projection's cells take the same scopes by row and column.
func TestClassicScopes(t *testing.T) {
	grid := fetchMap(scopeFixture(t, "bold_first_column"), "grid")
	layout, _ := tableLayout("../../..", grid, nil)
	head, body := classicScopes(layout, 0), classicScopes(layout, 2)
	if head(0) != "col" || head(2) != "col" || body(0) != "row" || body(1) != "" {
		t.Fatalf("scopes %q %q %q %q", head(0), head(2), body(0), body(1))
	}
}

// cellOpener is a cell's start tag up to its scope, and the text of its first span.
var cellOpener = regexp.MustCompile(`<(t[hd]) (?:(scope="[a-z]+") )?[^>]*data-rich-cell="([^"]+)"[^>]*>`)

// The page's header cells (decision 131): booktabs' head row is <th scope="col">, a bold first
// column below it <th scope="row">, \multicolumn group headings and their label row <th
// scope="col">, and a table ruled throughout has none. RELATEX_UPDATE_GOLDEN=1 rewrites the golden.
func TestTableHeaderScopes(t *testing.T) {
	var outline strings.Builder
	for _, name := range []string{"bold_first_column", "multicolumn_groups", "rule_after_first_column", "rule_after_every_column"} {
		page := testPaper(nil, nil).TableGridSpan(scopeFixture(t, name))
		outline.WriteString("# " + name + "\n")
		for _, match := range cellOpener.FindAllStringSubmatch(page, -1) {
			outline.WriteString(match[3] + " " + match[1] + " " + match[2] + "\n")
		}
	}
	path := filepath.Join("testdata", "table-scopes.golden")
	if os.Getenv("RELATEX_UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(path, []byte(outline.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	golden, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if outline.String() != string(golden) {
		t.Fatalf("header cells differ from %s:\n%s", path, outline.String())
	}
}

func TestMultiTierTableHeaderIDsAndHeaders(t *testing.T) {
	page := testPaper(nil, nil).TableGridSpan(scopeFixture(t, "multicolumn_groups"))
	for _, want := range []string{
		`<thead>`,
		`</thead><tbody>`,
		`<th scope="colgroup" id="t-multicolumn_groups-c0-1" data-rich-cell="c0-1"`,
		`<th scope="col" id="t-multicolumn_groups-c1-1" headers="t-multicolumn_groups-c0-1" data-rich-cell="c1-1"`,
		`<td headers="t-multicolumn_groups-c0-1 t-multicolumn_groups-c1-1 t-multicolumn_groups-c2-0" data-rich-cell="c2-1"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("multicolumn_groups missing %q\n%s", want, page)
		}
	}
}

func TestMultirowLabelsCoverOnlyTheirOwnRows(t *testing.T) {
	page := testPaper(nil, nil).TableGridSpan(scopeFixture(t, "multirow_first_column"))
	for _, want := range []string{
		`<th scope="row" id="t-multirow_first_column-c1-0" data-rich-cell="c1-0" rowspan="2"`,
		`<th scope="row" id="t-multirow_first_column-c3-0" data-rich-cell="c3-0" rowspan="2"`,
		`<td headers="t-multirow_first_column-c0-1 t-multirow_first_column-c1-0" data-rich-cell="c1-1"`,
		`<td headers="t-multirow_first_column-c0-1 t-multirow_first_column-c1-0" data-rich-cell="c2-1"`,
		`<td headers="t-multirow_first_column-c0-1 t-multirow_first_column-c3-0" data-rich-cell="c3-1"`,
		`<td headers="t-multirow_first_column-c0-2 t-multirow_first_column-c3-0" data-rich-cell="c4-2"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(page, `scope="rowgroup"`) || strings.Count(page, ` headers="`) != 8 {
		t.Errorf("one shared tbody, got %d group scopes and %d explicit associations", strings.Count(page, `scope="rowgroup"`), strings.Count(page, ` headers="`))
	}
	plain := testPaper(nil, nil).TableGridSpan(scopeFixture(t, "multirow_first_column_numbers"))
	if strings.Contains(plain, `scope="row`) || strings.Contains(plain, ` headers="`) {
		t.Error("rowspan alone made a data cell into a header")
	}
}

func TestMultirowLabelsWithoutColumnHeadings(t *testing.T) {
	span := scopeFixture(t, "multirow_first_column")
	grid := fetchMap(span, "grid")
	grid["author_header_rows"] = []any{}
	grid["author_header_columns"] = []any{int64(0)}
	page := testPaper(nil, nil).TableGridSpan(span)
	if !strings.Contains(page, `<td headers="t-multirow_first_column-c3-0" data-rich-cell="c4-1"`) {
		t.Error("missing row label with no column headings")
	}
}
