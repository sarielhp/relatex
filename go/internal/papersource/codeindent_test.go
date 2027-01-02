package papersource

import (
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
)

const codePt = 65536

// setLine is a line of a listing as TeX sets it: runs of text, each at its place in points, every glyph 5 pt wide.
type setLine struct {
	y    int64
	runs []setRun
}

type setRun struct {
	x    int64
	text string
}

// codePage is the glyph map page of the lines, each a paragraph of its own (owner 1, 2, ...) of listing 7.
func codePage(t *testing.T, lines []setLine) (glyphMapPage, []*reading.FlowCandidate) {
	t.Helper()
	columns := map[string][]any{}
	add := func(row map[string]any) {
		for name, value := range row {
			columns[name] = append(columns[name], value)
		}
	}
	candidates := []*reading.FlowCandidate{}
	x, y := int64(0), int64(0)
	for index, line := range lines {
		owner := int64(index + 1)
		items := []*reading.FlowItem{}
		for _, run := range line.runs {
			at, space := run.x*codePt, ""
			for _, letter := range run.text {
				if letter == ' ' {
					at, space = at+5*codePt, " "
					continue
				}
				items = append(items, &reading.FlowItem{Type: "text", Text: string(letter), Space: space})
				space = ""
				add(map[string]any{"text": string(letter), "dx": at - x, "dy": line.y*codePt - y, "owner": owner, "slot": len(items), "flags": 0, "font": 1, "char": 1})
				x, y, at = at, line.y*codePt, at+5*codePt
			}
		}
		candidates = append(candidates, &reading.FlowCandidate{Owner: owner, BoxEntity: 7, Group: "paragraph", Role: "code", Items: items})
	}
	data, err := json.Marshal(map[string]any{"page": 1, "glyphs": columns, "metrics": map[string]any{"1:1": []int64{5 * codePt, codePt, 0}},
		"fonts": map[string]any{"1": map[string]any{"name": "f", "size": 10 * codePt}}})
	if err != nil {
		t.Fatal(err)
	}
	var page glyphMapPage
	if err := json.Unmarshal(data, &page); err != nil {
		t.Fatal(err)
	}
	return page, candidates
}

func TestCodeIndents(t *testing.T) {
	for name, test := range map[string]struct {
		width int64
		lines []setLine
		want  string // owner:slot=columns, ...
	}{
		"columns right of the leftmost line": {5, []setLine{{10, []setRun{{100, "def f"}}}, {20, []setRun{{120, "for i"}}}, {30, []setRun{{140, "p"}}}},
			"2:1=4 3:1=8"},
		"a line that starts with a digit is code": {5, []setLine{{10, []setRun{{100, "a = [1"}}}, {20, []setRun{{110, "404 x"}}}, {30, []setRun{{110, "12"}}}},
			"2:1=2 3:1=2"},
		"behind a number, the longest leaving one space": {5, []setLine{{10, []setRun{{80, "9"}, {100, "if"}}}, {20, []setRun{{75, "10"}, {110, "x"}}}, {30, []setRun{{75, "11"}}}},
			"1:2=2 2:3=3"},
		"without a recorded width, listings' own": {0, []setLine{{10, []setRun{{100, "ab"}}}, {20, []setRun{{118, "c"}}}, {30, []setRun{{109, "d"}}}},
			"2:1=4 3:1=2"},
	} {
		page, candidates := codePage(t, test.lines)
		owners := codeOwners(candidates, []printtree.Entity{{ID: 7, Type: "listing"}})
		widths := map[int64]int64{}
		if test.width > 0 {
			widths[7] = test.width * codePt
		}
		indents, lines, runs := map[reading.SlotKey]int64{}, map[*tabbingLine]*codeLine{}, []*tabbingRun{}
		sets := codeRuns(codeLines(page, owners, nil))
		numbered := numberedListings(sets)
		for _, set := range sets {
			run := &tabbingRun{page: 1}
			for _, line := range measuredCode(set, numbered[set[0].group], widths) {
				run.lines, lines[&line.tabbingLine] = append(run.lines, &line.tabbingLine), line
			}
			runs = append(runs, run)
		}
		indentCode(runs, lines, widths, indents)
		want := map[reading.SlotKey]int64{}
		for entry := range strings.FieldsSeq(test.want) {
			var key reading.SlotKey
			var columns int64
			if _, err := fmt.Sscanf(entry, "%d:%d=%d", &key.Owner, &key.Slot, &columns); err != nil {
				t.Fatal(err)
			}
			want[key] = columns
		}
		if !maps.Equal(indents, want) {
			t.Errorf("%s: %v, want %v", name, indents, want)
		}
	}
}

// A listing that is not in the print tree (one set in a box) has no lines of its own.
func TestCodeOwnersAreLinesOfAListing(t *testing.T) {
	candidates := []*reading.FlowCandidate{{Owner: int64(1), BoxEntity: 7, Group: "paragraph", Role: "code"},
		{Owner: int64(2), BoxEntity: 9, Group: "paragraph", Role: "code"}, {Owner: int64(3), BoxEntity: 7, Group: "hbox", Role: "code"},
		{Owner: int64(4), BoxEntity: 8, Group: "paragraph", Role: "code"}}
	tree := []printtree.Entity{{ID: 7, Type: "listing"}, {ID: 8, Type: "formula", Parent: 7}, {ID: 9, Type: "cell"}}
	got := codeOwners(candidates, tree)
	if len(got) != 2 || got[1] == nil || got[4] == nil {
		t.Errorf("owners = %v, want 1 and 4", got)
	}
}

func TestNumberedListings(t *testing.T) {
	counts := []setLine{{20, []setRun{{100, "2    1862"}}}, {30, []setRun{{100, "3     120"}}}}
	numbered := []setLine{{20, []setRun{{80, "2"}, {100, "if x"}}}, {30, []setRun{{80, "3"}, {100, "y"}}}}
	for name, test := range map[string]struct {
		pages [][]setLine
		want  bool
	}{
		"rows that read as numbered lines":                {[][]setLine{counts}, true},
		"the page before has a command and the first row": {[][]setLine{{{10, []setRun{{100, ">>> count"}}}, {20, []setRun{{100, "1    9148"}}}}, counts}, false},
		"the page before has only the command":            {[][]setLine{{{10, []setRun{{100, ">>> count"}}}}, counts}, false},
		"numbers on both pages":                           {[][]setLine{{{10, []setRun{{80, "1"}, {100, "def f"}}}}, numbered}, true},
		"every second line has its number": {[][]setLine{{{10, []setRun{{100, "a"}}}},
			{{10, []setRun{{80, "2"}, {100, "b"}}}, {20, []setRun{{100, "c"}}}, {30, []setRun{{80, "4"}, {100, "d"}}}}}, true},
	} {
		sets := [][]*codeLine{}
		for _, lines := range test.pages {
			page, candidates := codePage(t, lines)
			sets = append(sets, codeRuns(codeLines(page, codeOwners(candidates, []printtree.Entity{{ID: 7, Type: "listing"}}), nil))...)
		}
		if got := numberedListings(sets)[1]; got != test.want {
			t.Errorf("%s: %v, want %v", name, got, test.want)
		}
	}
}
