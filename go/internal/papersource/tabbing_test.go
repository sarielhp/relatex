package papersource

import (
	"maps"
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
)

func TestTabbingLineLevels(t *testing.T) {
	const pt = 65536
	line := func(owner, left, width, y int64) *tabbingLine {
		return &tabbingLine{start: reading.SlotKey{Owner: owner, Slot: 1}, left: left, right: left + width, y: y, group: 1}
	}
	set := &tabbingSet{owners: map[int64]int{1: 1, 2: 1, 3: 1, 4: 1}}
	for name, test := range map[string]struct {
		lines []*tabbingLine
		want  map[reading.SlotKey]int
	}{
		"levels by where each line starts": {
			[]*tabbingLine{line(1, 0, 50*pt, 1), line(2, 13*pt, 9*pt, 2), line(3, 27*pt, 80*pt, 3), line(4, 13*pt+10, 9*pt, 4)},
			map[reading.SlotKey]int{{Owner: 2, Slot: 1}: 1, {Owner: 3, Slot: 1}: 2, {Owner: 4, Slot: 1}: 1},
		},
		"lines centred on one axis carry none": {
			[]*tabbingLine{line(1, 0, 100*pt, 1), line(2, 20*pt, 60*pt, 2)}, map[reading.SlotKey]int{},
		},
		"the next column starts its own run": {
			[]*tabbingLine{line(1, 0, 50*pt, 9), line(2, 300*pt, 50*pt, 1)}, map[reading.SlotKey]int{},
		},
	} {
		got := map[reading.SlotKey]int{}
		for _, run := range joinRuns(pageRuns(test.lines, 1)) {
			set.levelRun(run.lines, got)
		}
		if !maps.Equal(got, test.want) {
			t.Errorf("%s: %v, want %v", name, got, test.want)
		}
	}
}

// An \mbox inside a formula or a table cell carries the mark of a tabbing line in a list, and is none; the lines around
// it stay one tabbing, which material outside a list ends.
func TestBoxesInFormulasAndCellsAreNoTabbingLines(t *testing.T) {
	line := func(owner, box int64, group string) *reading.FlowCandidate {
		return &reading.FlowCandidate{Owner: owner, BoxEntity: box, Group: group, Role: "paragraph", ItemLabel: true}
	}
	tree := []printtree.Entity{{ID: 1, Type: "table"}, {ID: 2, Type: "cell", Parent: 1}, {ID: 3, Type: "formula", Parent: 2},
		{ID: 4, Type: "formula"}, {ID: 5, Type: "furniture"}}
	got, cells := tabbingOwners([]*reading.FlowCandidate{line(10, 0, "hbox"), line(11, 4, "math"), line(12, 4, "hbox"),
		line(13, 2, "hbox"), line(14, 3, "math"), line(18, 0, "adjusted_hbox"),
		{Owner: int64(19), BoxEntity: 5, Group: "paragraph", Role: "paragraph"}, {Owner: int64(15), Group: "hbox", Role: "paragraph"},
		{Owner: int64(16), Group: "paragraph", Role: "paragraph"}, {Owner: int64(20), Group: "hbox", Role: "paragraph"}, line(17, 0, "hbox")}, tree)
	if want := (map[int64]int{10: 1, 11: 1, 18: 1, 15: 1, 17: 2}); !maps.Equal(got, want) {
		t.Errorf("owners = %v, want %v", got, want)
	}
	if want := (map[int64]int{13: 1, 14: 1}); !maps.Equal(cells, want) {
		t.Errorf("cells = %v, want %v", cells, want)
	}
}

// tabbingPage is a page whose glyphs are 10 pt text (7 pt high) at the given places.
func tabbingPage(glyphs []pageGlyph) glyphMapPage {
	page := glyphMapPage{Metrics: map[string][]int64{"1:1": {5 * levelPoint, 7 * levelPoint, 0}}}
	g, x, y := &page.Glyphs, int64(0), int64(0)
	for _, glyph := range glyphs {
		left, down := glyph.x*levelPoint, glyph.y*levelPoint
		g.Text = append(g.Text, "a")
		g.DX, g.DY = append(g.DX, left-x), append(g.DY, down-y)
		g.Owner, g.Slot = append(g.Owner, glyph.owner), append(g.Slot, glyph.slot)
		g.Formula, g.BoxEntity = append(g.Formula, glyph.formula), append(g.BoxEntity, glyph.box)
		g.Flags, g.Font, g.Char = append(g.Flags, 0), append(g.Font, 1), append(g.Char, 1)
		x, y = left, down
	}
	return page
}

const levelPoint = 65536

type pageGlyph struct{ owner, slot, x, y, formula, box int64 }

// Raised and lowered pieces stand in the line they are set in; only the line's first glyph starts it.
func TestTabbingLineHoldsItsRaisedPieces(t *testing.T) {
	set := &tabbingSet{owners: map[int64]int{1: 1, 2: 1, 3: 1, 4: 1, 5: 1, 6: 1, 7: 1}, tables: map[int64]int{9: 1},
		innerBoxes: map[int64]printtree.Entity{7: {ID: 7, Type: "cell"}}}
	lines := set.pageLines(tabbingPage([]pageGlyph{
		{owner: 1, slot: 1, x: 0, y: 100},
		{owner: 2, slot: 1, x: 10, y: 112}, {owner: 3, slot: 1, x: 16, y: 110}, {owner: 2, slot: 2, x: 20, y: 112}, {owner: 4, slot: 1, x: 24, y: 114},
		{owner: 5, slot: 1, x: 10, y: 120}, {owner: 6, slot: 1, x: 15, y: 124},
		{owner: 7, slot: 1, x: 22, y: 130, formula: 3}, {owner: 7, slot: 2, x: 20, y: 136, formula: 3}, {owner: 6, slot: 9, x: 30, y: 136},
		{owner: 9, slot: 1, x: 13, y: 148, box: 7}, {owner: 9, slot: 2, x: 13, y: 160, box: 7}, {owner: 6, slot: 20, x: 30, y: 154},
	}))
	got := []reading.SlotKey{}
	for _, line := range lines {
		got = append(got, line.start)
	}
	want := []reading.SlotKey{{Owner: 1, Slot: 1}, {Owner: 2, Slot: 1}, {Owner: 5, Slot: 1}, {Owner: 7, Slot: 1}}
	if !slices.Equal(got, want) {
		t.Errorf("lines start at %v, want %v", got, want)
	}
	if last := lines[3]; last.left != 20*levelPoint {
		t.Errorf("the formula's line starts at %d", last.left/levelPoint)
	}
}

// A tabbing broken over pages and columns keeps its tab stops, each line measured from its column's left edge; columns
// the page geometry does not name are levelled by themselves.
func TestTabbingKeepsItsStopsOverPages(t *testing.T) {
	line := func(owner, left, y int64) *tabbingLine {
		return &tabbingLine{start: reading.SlotKey{Owner: owner}, left: texInch + left*levelPoint, right: texInch + (left+50)*levelPoint, y: y, group: 1}
	}
	records := []map[string]any{
		{"kind": "page", "type": "geometry", "text_width_sp": int64(400 * levelPoint), "column_sep_sp": int64(20 * levelPoint),
			"odd_side_margin_sp": int64(30 * levelPoint), "even_side_margin_sp": int64(60 * levelPoint), "two_side": true, "two_column": false},
		{"kind": "page", "type": "geometry_delta", "page": int64(4), "text_width_sp": int64(400 * levelPoint), "two_column": true},
	}
	set := &tabbingSet{owners: map[int64]int{1: 1, 2: 1, 3: 1, 4: 1}}
	for name, test := range map[string]struct {
		pages [][]*tabbingLine
		first int64
		want  map[int64]int
	}{
		"two-sided pages":      {[][]*tabbingLine{{line(1, 30, 1), line(2, 43, 2)}, {line(3, 86, 1), line(4, 73, 2)}}, 1, map[int64]int{2: 1, 3: 2, 4: 1}},
		"two columns":          {[][]*tabbingLine{{line(1, 60, 1), line(2, 86, 2), line(3, 283, 1)}, {line(4, 56, 1)}}, 4, map[int64]int{2: 2, 3: 1, 4: 2}},
		"columns of multicols": {[][]*tabbingLine{{line(1, 30, 1), line(2, 43, 2), line(3, 243, 1), line(4, 256, 2)}}, 1, map[int64]int{2: 1, 4: 1}},
	} {
		columns, runs := newTextColumns(records, nil), []*tabbingRun{}
		for at, lines := range test.pages {
			for _, run := range pageRuns(lines, test.first+int64(at)) {
				columns.place(run)
				runs = append(runs, run)
			}
		}
		levels, got := map[reading.SlotKey]int{}, map[int64]int{}
		for _, run := range joinRuns(runs) {
			set.levelRun(run.lines, levels)
		}
		for start, level := range levels {
			got[start.Owner] = level
		}
		if !maps.Equal(got, test.want) {
			t.Errorf("%s: %v, want %v", name, got, test.want)
		}
	}
}

// The lines of a tabbing in a proof or an item carry its role: the tabbing of another item is another one, and a
// paragraph ends it.
func TestTabbingLinesInAnItem(t *testing.T) {
	line := func(owner, entity int64, role string) *reading.FlowCandidate {
		return &reading.FlowCandidate{Owner: owner, Entity: entity, Group: "hbox", Role: role, ItemLabel: true}
	}
	got, _ := tabbingOwners([]*reading.FlowCandidate{line(1, 1, "proof"), line(2, 1, "proof"), {Owner: int64(3), Entity: int64(1), Group: "paragraph", Role: "proof"},
		line(4, 2, "list_item"), line(5, 2, "list_item"), line(6, 3, "list_item"), line(7, 4, "section")}, nil)
	if want := (map[int64]int{1: 1, 2: 1, 4: 2, 5: 2, 6: 3}); !maps.Equal(got, want) {
		t.Errorf("owners = %v, want %v", got, want)
	}
}

// A label printed on the first line of a tabbing is no text of the line and sets no level; the words that stand in a
// box before or after its tabbing are none of its lines, those of a paragraph that read the lines again are.
func TestTabbingLinesLeaveOutLabelsAndTheTextBefore(t *testing.T) {
	tree := []printtree.Entity{{ID: 1, Parent: 2, Type: "label"}, {ID: 2, Type: "note"}}
	input := &reading.StreamInput{FlowCandidates: []*reading.FlowCandidate{
		{Owner: int64(9), BoxEntity: 2, Group: "hbox", Role: "list_item", ItemLabel: true},
		{Owner: int64(10), BoxEntity: 2, Group: "hbox", Role: "list_item", ItemLabel: true, Items: []*reading.FlowItem{{Type: "text"}}}}}
	input.FlowRows = []reading.FlowRowRecord{{Owner: int64(11), Slot: int64(2)}}
	set := newTabbingSet(input, tree)
	lines := set.pageLines(tabbingPage([]pageGlyph{{9, 1, 0, 100, 0, 1}, {10, 1, 20, 100, 0, 2}, {8, 1, 5, 50, 0, 2}, {11, 1, 30, 112, 0, 2},
		{12, 1, 10, 124, 0, 2}}))
	starts := []reading.SlotKey{}
	for _, line := range lines {
		starts = append(starts, line.start)
	}
	if want := []reading.SlotKey{{Owner: 10, Slot: 1}, {Owner: 11, Slot: 1}}; !slices.Equal(starts, want) {
		t.Errorf("line starts = %v, want %v", starts, want)
	}
	if want := (map[int64]bool{9: true}); !maps.Equal(set.labelOwners, want) {
		t.Errorf("label owners = %v, want %v", set.labelOwners, want)
	}
}

// The text of a footnote called in a line of a tabbing is read before the line and does not end the tabbing.
func TestFootnoteDoesNotEndATabbing(t *testing.T) {
	line := func(owner int64) *reading.FlowCandidate {
		return &reading.FlowCandidate{Owner: owner, Entity: int64(0), Group: "hbox", Role: "paragraph", ItemLabel: true}
	}
	note := func(owner int64, group, role string, marked bool) *reading.FlowCandidate {
		return &reading.FlowCandidate{Owner: owner, Entity: owner, BoxEntity: 8, Group: group, Role: role, ItemLabel: marked}
	}
	got, _ := tabbingOwners([]*reading.FlowCandidate{line(1), note(2, "hbox", "footnote", false), note(3, "hbox", "list_item", true),
		note(4, "paragraph", "list_item", false), line(5), line(6)}, []printtree.Entity{{ID: 7, Type: "note"}, {ID: 8, Parent: 7, Type: "label"}})
	if want := (map[int64]int{1: 1, 5: 1, 6: 1}); !maps.Equal(got, want) {
		t.Errorf("owners = %v, want %v", got, want)
	}
}

// The head of a theorem is one marked box; a page that begins in the theorem makes no lines of a tabbing of the displays
// after it. A tabbing in it goes on over the page.
func TestHeadOfAPageInATheorem(t *testing.T) {
	box := func(owner int64, group string, marked bool) *reading.FlowCandidate {
		return &reading.FlowCandidate{Owner: owner, Entity: int64(1), Group: group, Role: "theorem", ItemLabel: marked}
	}
	head := func(owner int64) *reading.FlowCandidate {
		return &reading.FlowCandidate{Owner: owner, BoxEntity: 5, Group: "paragraph", Role: "paragraph"}
	}
	tree := []printtree.Entity{{ID: 5, Type: "furniture"}}
	got, _ := tabbingOwners([]*reading.FlowCandidate{box(1, "hbox", true), head(2), box(3, "math", false), box(4, "paragraph", false),
		box(5, "hbox", true), box(6, "hbox", true), head(7), box(8, "hbox", false)}, tree)
	if want := (map[int64]int{1: 1, 5: 2, 6: 2, 8: 2}); !maps.Equal(got, want) {
		t.Errorf("owners = %v, want %v", got, want)
	}
}

// The squares of a Young tableau are boxes of rules, and the texts of a picture stand where it draws them: neither are
// lines of a tabbing. The formulas of a tabbing without words are.
func TestDrawingsAreNoTabbings(t *testing.T) {
	box := func(owner, entity int64, kinds ...string) *reading.FlowCandidate {
		candidate := &reading.FlowCandidate{Owner: owner, BoxEntity: entity, Group: "hbox", Role: "proof", ItemLabel: true}
		for _, kind := range kinds {
			candidate.Items = append(candidate.Items, &reading.FlowItem{Type: kind})
		}
		return candidate
	}
	candidates := []*reading.FlowCandidate{box(1, 0, "rule"), box(2, 0, "rule", "unsupported"), {Owner: int64(3), Group: "paragraph"},
		box(4, 0, "rule", "text"), box(5, 0, "rule"), {Owner: int64(6), Group: "paragraph"},
		{Owner: int64(7), Group: "math", Role: "proof", ItemLabel: true}, {Owner: int64(8), Group: "paragraph"}, box(9, 8, "text")}
	set := newTabbingSet(&reading.StreamInput{FlowCandidates: candidates}, []printtree.Entity{{ID: 8, Type: "picture"}})
	if want := (map[int64]int{4: 2, 5: 2, 7: 3}); !maps.Equal(set.owners, want) {
		t.Errorf("owners = %v, want %v", set.owners, want)
	}
}

// Multi-part tabbing rows keep all fields on the same baseline as parts of one line, join their flow owners into one
// row, and record the tab stop widths (in 2 em steps) of each further part while keeping formulas inside their field.
func TestTabbingRowPartsJoinAndTabStops(t *testing.T) {
	page := tabbingPage([]pageGlyph{
		// Row 1: Select at stop 1 (18pt)
		{owner: 1, slot: 1, x: 18, y: 100},
		// Row 2: "0." (owner 2, x=0) \> "If" (owner 4, x=18) $N$ (owner 3, x=26) "then" (owner 4, x=34)
		{owner: 2, slot: 1, x: 0, y: 112},
		{owner: 4, slot: 1, x: 18, y: 112},
		{owner: 3, slot: 1, x: 26, y: 112, formula: 1},
		{owner: 4, slot: 2, x: 34, y: 112},
		// Row 3: "3a." (owner 5, x=0) \> \> "If" (owner 6, x=36)
		{owner: 5, slot: 1, x: 0, y: 124},
		{owner: 6, slot: 1, x: 36, y: 124},
		// Row 4: "then" (owner 7, x=72)
		{owner: 7, slot: 1, x: 72, y: 136},
		// Row 5: wide column jump: "Short" (owner 8, x=0) \> "Value" (owner 9, x=75)
		{owner: 8, slot: 1, x: 0, y: 148},
		{owner: 9, slot: 1, x: 75, y: 148},
	})
	page.Fonts = map[string]struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
	}{"1": {Size: 10 * levelPoint}}
	set := &tabbingSet{
		owners:      map[int64]int{1: 1, 2: 1, 3: 1, 4: 1, 5: 1, 6: 1, 7: 1, 8: 1, 9: 1},
		fieldOwners: map[int64]bool{1: true, 2: true, 4: true, 5: true, 6: true, 7: true, 8: true, 9: true},
	}
	lines := set.pageLines(page)
	if len(lines) != 5 {
		t.Fatalf("got %d lines, want 5", len(lines))
	}
	levels, tabs, joins := map[reading.SlotKey]int{}, map[reading.SlotKey]int{}, map[int64]int{}
	nextLine := 0
	for _, run := range joinRuns(pageRuns(lines, 1)) {
		set.levelTabbingRun(run.lines, levels, tabs, joins, &nextLine)
	}
	wantLevels := map[reading.SlotKey]int{{Owner: 1, Slot: 1}: 1, {Owner: 7, Slot: 1}: 3}
	if !maps.Equal(levels, wantLevels) {
		t.Errorf("levels = %v, want %v", levels, wantLevels)
	}
	wantTabs := map[reading.SlotKey]int{{Owner: 4, Slot: 1}: 1, {Owner: 6, Slot: 1}: 2, {Owner: 9, Slot: 1}: 4}
	if !maps.Equal(tabs, wantTabs) {
		t.Errorf("tabs = %v, want %v", tabs, wantTabs)
	}
	if joins[2] == 0 || joins[2] != joins[3] || joins[2] != joins[4] {
		t.Errorf("row 2 owners not joined: %v", joins)
	}
	if joins[5] == 0 || joins[5] != joins[6] || joins[5] == joins[2] {
		t.Errorf("row 3 owners not joined apart from row 2: %v", joins)
	}
	if joins[1] != 0 || joins[7] != 0 {
		t.Errorf("single-part rows should not be in joins: %v", joins)
	}
}

// The lowered E of \TeX and a raised word are flow owners of their own in a field: no tab stops, and joined with their line.
// A raised word alone in a field stands apart from the words before it.
func TestRaisedBoxesOfATabbingLineAreNoFields(t *testing.T) {
	set := &tabbingSet{
		owners:      map[int64]int{1: 1, 2: 1, 3: 1, 4: 1, 5: 1, 6: 1},
		fieldOwners: map[int64]bool{1: true, 2: true, 3: true, 4: true, 5: true, 6: true},
	}
	page := tabbingPage([]pageGlyph{
		// "T" "E" "X" (owner 2, its E owner 1)
		{owner: 2, slot: 1, x: 0, y: 100}, {owner: 1, slot: 1, x: 5, y: 102}, {owner: 2, slot: 2, x: 10, y: 100},
		// a raised mark (owner 3) before its word (owner 4)
		{owner: 3, slot: 1, x: 0, y: 116}, {owner: 4, slot: 1, x: 5, y: 120},
		// a word (owner 5) and a raised one behind a tab (owner 6)
		{owner: 5, slot: 1, x: 0, y: 140}, {owner: 6, slot: 1, x: 60, y: 136},
	})
	page.Fonts = map[string]struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
	}{"1": {Size: 10 * levelPoint}}
	levels, tabs, joins, nextLine := map[reading.SlotKey]int{}, map[reading.SlotKey]int{}, map[int64]int{}, 0
	for _, run := range joinRuns(pageRuns(set.pageLines(page), 1)) {
		set.levelTabbingRun(run.lines, levels, tabs, joins, &nextLine)
	}
	if want := (map[int64]int{1: 1, 2: 1, 3: 2, 4: 2, 5: 3, 6: 3}); !maps.Equal(joins, want) {
		t.Errorf("joins = %v, want %v", joins, want)
	}
	if want := (map[reading.SlotKey]int{{Owner: 6, Slot: 1}: 3}); !maps.Equal(tabs, want) {
		t.Errorf("tabs = %v, want %v", tabs, want)
	}
}
