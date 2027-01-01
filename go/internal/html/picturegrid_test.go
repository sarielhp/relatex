package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// placedFloat is a float of pictures 100 wide and 50 high at the given places, each with words under it, and a caption.
func placedFloat(at ...[2]int64) (*paperdoc.Node, map[string]*paperdoc.Node) {
	const unit = 65536
	nodes := map[string]*paperdoc.Node{"caption": {ID: "caption", Type: "float_caption"}}
	float := &paperdoc.Node{ID: "float", Type: "figure_float"}
	var places []any
	for index, place := range at {
		name := string(rune('a' + index))
		nodes[name] = &paperdoc.Node{ID: name, Type: "paragraph", Content: []*paperdoc.Span{{Type: "image", ID: &name}}}
		nodes[name+"-text"] = &paperdoc.Node{ID: name + "-text", Type: "paragraph"}
		float.Children = append(float.Children, name, name+"-text")
		places = append(places, map[string]any{"image": name, "x_sp": place[0] * unit, "y_sp": place[1] * unit, "width_sp": int64(100 * unit), "height_sp": int64(50 * unit)})
	}
	float.Children = append(float.Children, "caption")
	float.Semantics = &paperdoc.Semantics{Extra: map[string]any{paperdoc.PlacesKey: places}}
	return float, nodes
}

func TestPicturesBesideOneAnother(t *testing.T) {
	figure := gridOf(placedFloat([2]int64{0, 0}, [2]int64{120, 0}, [2]int64{0, 90}, [2]int64{120, 90}))
	grid, styles := figure.style, figure.children
	if !strings.HasPrefix(grid, "display:grid;grid-template-columns:minmax(0,1fr) minmax(0,119.6pt) minmax(0,119.6pt)") {
		t.Errorf("the grid is %q", grid)
	}
	for child, want := range map[string]string{"a": "grid-column:2 / span 1;grid-row:1;justify-self:center", "b": "grid-column:3 / span 1;grid-row:1;justify-self:center",
		"b-text": "grid-column:3 / span 1;grid-row:2;justify-self:center", "c": "grid-column:2 / span 1;grid-row:3;justify-self:center", "caption": "grid-row:5"} {
		if styles[child] != want {
			t.Errorf("%s has %q, want %q", child, styles[child], want)
		}
	}
}

// Printed down the first column and then the second, as minipages are.
func TestPicturesInColumns(t *testing.T) {
	styles := gridOf(placedFloat([2]int64{0, 0}, [2]int64{0, 90}, [2]int64{120, 0}, [2]int64{120, 90})).children
	if styles["b"] != "grid-column:2 / span 1;grid-row:3;justify-self:center" || styles["c"] != "grid-column:3 / span 1;grid-row:1;justify-self:center" {
		t.Errorf("the columns are rows: %v", styles)
	}
}

// Three over two: each row fills the figure.
func TestRowsOfDifferentNumbers(t *testing.T) {
	figure := gridOf(placedFloat([2]int64{0, 0}, [2]int64{110, 0}, [2]int64{220, 0}, [2]int64{50, 90}, [2]int64{170, 90}))
	grid, styles := figure.style, figure.children
	if !strings.HasSuffix(grid, "repeat(6,minmax(0,1fr))") || !strings.HasPrefix(styles["e"], "grid-column:4 / span 3;grid-row:3") {
		t.Errorf("grid %q, last picture %q", grid, styles["e"])
	}
}

func TestPicturesUnderOneAnotherStay(t *testing.T) {
	if grid := gridOf(placedFloat([2]int64{0, 0}, [2]int64{0, 90})).style; grid != "" {
		t.Errorf("a grid of one column: %q", grid)
	}
	float, nodes := placedFloat([2]int64{0, 0}, [2]int64{120, 0})
	float.Semantics.Extra = nil
	if grid := gridOf(float, nodes).style; grid != "" {
		t.Errorf("a grid without places: %q", grid)
	}
}

// Two minipages of two pictures are one paragraph: its pictures go down the first column, then the second (papers6/0755).
func TestParagraphOfPicturesInColumns(t *testing.T) {
	float, nodes := placedFloat([2]int64{0, 0}, [2]int64{0, 60}, [2]int64{120, 0}, [2]int64{120, 60})
	all := &paperdoc.Node{ID: "all", Type: "paragraph"}
	blank := " "
	for _, name := range []string{"a", "b", "c", "d"} {
		all.Content = append(all.Content, nodes[name].Content[0], &paperdoc.Span{Type: "text", Text: &blank})
	}
	nodes["all"], float.Children = all, []string{"all", "caption"}
	grid := gridOf(float, nodes)
	if grid.style != "" || !strings.HasPrefix(grid.children["all"], "display:grid") {
		t.Errorf("figure %q, paragraph %q", grid.style, grid.children["all"])
	}
	if !strings.HasSuffix(grid.children["all"], "grid-template-rows:repeat(2,auto);grid-auto-flow:column") {
		t.Errorf("the pictures do not go down the columns: %q", grid.children["all"])
	}
	word := "and"
	all.Content[1].Text = &word
	if grid := gridOf(float, nodes); grid.children["all"] != "" {
		t.Errorf("a paragraph with words is a grid: %q", grid.children["all"])
	}
}

// A column rounded down would shrink its picture, 55.3335 pt wide (papers6/0755).
func TestColumnsHoldTheirPictures(t *testing.T) {
	band := []gridColumn{{place: htmlkit.Place{Right: 3639997}}}
	if widths := trackWidths([][]gridColumn{band}); widths != "minmax(0,55.4pt)" {
		t.Errorf("the column is %q", widths)
	}
}

// A stack of pictures is as wide as the widest of them, not as the first (papers3/0669: the second was squeezed).
func TestAStackIsAsWideAsItsWidestPicture(t *testing.T) {
	float, nodes := placedFloat([2]int64{0, 0}, [2]int64{0, 60})
	places, ok := float.Semantics.Extra[paperdoc.PlacesKey].([]any)
	second, known := places[1].(map[string]any)
	if !ok || !known {
		t.Fatal("no places")
	}
	second["width_sp"] = int64(130 * 65536)
	nodes["all"] = &paperdoc.Node{ID: "all", Type: "paragraph", Content: []*paperdoc.Span{nodes["a"].Content[0], nodes["b"].Content[0]}}
	float.Children = []string{"all", "caption"}
	if got := gridOf(float, nodes).children["all"]; !strings.HasSuffix(got, "grid-template-columns:minmax(0,129.6pt)") {
		t.Errorf("the paragraph is %q", got)
	}
}

// Two pictures in a row, each with its caption after it in the same paragraph: a picture and its words are one cell (papers/0045).
func TestParagraphOfPicturesWithCaptions(t *testing.T) {
	paragraph := func(tops ...[2]int64) (*paperdoc.Node, map[string]*paperdoc.Node, *paperdoc.Node) {
		float, nodes := placedFloat(tops...)
		all := &paperdoc.Node{ID: "all", Type: "paragraph"}
		for _, name := range []string{"a", "b"} {
			words := "(" + name + ") A caption"
			all.Content = append(all.Content, nodes[name].Content[0], &paperdoc.Span{Type: "text", Text: &words})
		}
		nodes["all"], float.Children = all, []string{"all", "caption"}
		return float, nodes, all
	}
	float, nodes, all := paragraph([2]int64{0, 0}, [2]int64{120, 0})
	grid := gridOf(float, nodes)
	if !strings.HasPrefix(grid.children["all"], "display:grid") || len(grid.captured) != 2 {
		t.Fatalf("no grid: %v", grid)
	}
	page, open, edges := &Paper{captured: grid.captured}, false, ""
	for index := range len(all.Content) + 1 {
		edges += page.cellEdge(all.Content, index, &open) + "."
	}
	if edges != `<span data-join="picture">..</span><span data-join="picture">..</span>.` {
		t.Errorf("the cells are %s", edges)
	}
	formula := "formula"
	all.Children, nodes[formula] = []string{formula}, &paperdoc.Node{ID: formula, Type: "math"}
	if grid := gridOf(float, nodes); len(grid.captured) != 2 {
		t.Errorf("a caption with a formula: %v", grid)
	}
	float, nodes, _ = paragraph([2]int64{0, 0}, [2]int64{0, 90})
	if grid := gridOf(float, nodes); !strings.HasPrefix(grid.children["all"], "display:grid") || strings.Contains(grid.children["all"], ") minmax") {
		t.Errorf("pictures under one another are no grid of one column: %v", grid)
	}
	float, nodes, _ = paragraph([2]int64{0, 0}, [2]int64{0, 53})
	if grid := gridOf(float, nodes); grid.children["all"] != "" || len(grid.captured) != 0 {
		t.Errorf("no words fit under the first picture: %v", grid)
	}
	float, nodes, all = paragraph([2]int64{0, 0}, [2]int64{120, 0})
	all.Content = all.Content[:3]
	if grid := gridOf(float, nodes); grid.children["all"] != "" {
		t.Errorf("words after one picture only: %v", grid)
	}
}

// A formula in a display between two side-by-side pictures gets the gap between them as its cell (papers3/0817);
// elsewhere (at an edge, or between stacked pictures) there is no grid.
func TestSignBetweenPictures(t *testing.T) {
	float, nodes := placedFloat([2]int64{0, 0}, [2]int64{120, 0})
	nodes["sign"] = &paperdoc.Node{ID: "sign", Type: "display_math"}
	float.Children = []string{"a", "sign", "b", "caption"}
	grid := gridOf(float, nodes)
	if !strings.Contains(grid.style, "minmax(min-content,20.0pt)") {
		t.Fatalf("expected middle math track, got %q", grid.style)
	}
	if grid.children["sign"] != "grid-column:3 / span 1;grid-row:1;justify-self:center" {
		t.Errorf("sign placement = %q", grid.children["sign"])
	}
	float.Children = []string{"sign", "a", "b", "caption"}
	if grid := gridOf(float, nodes); grid.style != "" {
		t.Errorf("leading sign should have no grid: %q", grid.style)
	}
	stacked, snodes := placedFloat([2]int64{0, 0}, [2]int64{0, 90})
	snodes["sign"] = &paperdoc.Node{ID: "sign", Type: "display_math"}
	stacked.Children = []string{"a", "sign", "b", "caption"}
	if grid := gridOf(stacked, snodes); grid.style != "" {
		t.Errorf("sign between stacked pictures should have no grid: %q", grid.style)
	}
	// Two pictures over a math-joined pair: the sign sits in a track of the printed gap and the trailing caption spans all columns.
	mixed, mnodes := placedFloat([2]int64{0, 0}, [2]int64{120, 0}, [2]int64{0, 90}, [2]int64{120, 90})
	mnodes["sign"] = &paperdoc.Node{ID: "sign", Type: "display_math"}
	mixed.Children = []string{"a", "a-text", "b", "b-text", "c", "sign", "d", "d-text", "caption"}
	mgrid := gridOf(mixed, mnodes)
	if !strings.HasSuffix(mgrid.style, "repeat(1,minmax(0,1fr)) minmax(0,19.9pt) repeat(1,minmax(0,1fr))") {
		t.Fatalf("expected a middle track of the printed gap, got %q", mgrid.style)
	}
	if mgrid.children["sign"] != "grid-column:1 / span 3;grid-row:3;justify-self:center" {
		t.Errorf("sign placement = %q", mgrid.children["sign"])
	}
	if mgrid.children["d-text"] != "grid-row:4" {
		t.Errorf("expected trailing row caption d-text to span all columns at row 4, got %q", mgrid.children["d-text"])
	}
}

// Side-by-side captions inside a column share one grid row (papers/1174).
func TestSideBySideCaptionBlocks(t *testing.T) {
	const unit = 65536
	float, nodes := placedFloat([2]int64{0, 0}, [2]int64{120, 0})
	nodes["a1"] = &paperdoc.Node{ID: "a1", Type: "paragraph"}
	nodes["a2"] = &paperdoc.Node{ID: "a2", Type: "paragraph"}
	nodes["c1"] = &paperdoc.Node{ID: "c1", Type: "float_caption"}
	nodes["b1"] = &paperdoc.Node{ID: "b1", Type: "paragraph"}
	nodes["b2"] = &paperdoc.Node{ID: "b2", Type: "paragraph"}
	nodes["c2"] = &paperdoc.Node{ID: "c2", Type: "float_caption"}
	float.Children = []string{"a", "a1", "a2", "c1", "b", "b1", "b2", "c2"}
	float.Semantics.Extra[htmlkit.BlockPlacesKey] = []any{
		map[string]any{"node": "a1", "x_sp": int64(0), "y_sp": int64(0), "width_sp": int64(30 * unit), "height_sp": int64(10 * unit)},
		map[string]any{"node": "a2", "x_sp": int64(60 * unit), "y_sp": int64(0), "width_sp": int64(30 * unit), "height_sp": int64(10 * unit)},
		map[string]any{"node": "b1", "x_sp": int64(120 * unit), "y_sp": int64(0), "width_sp": int64(30 * unit), "height_sp": int64(10 * unit)},
		map[string]any{"node": "b2", "x_sp": int64(180 * unit), "y_sp": int64(0), "width_sp": int64(30 * unit), "height_sp": int64(10 * unit)},
	}
	grid := gridOf(float, nodes)
	if grid.children["a"] != "grid-column:2 / span 2;grid-row:1;justify-self:center" ||
		grid.children["a1"] != "grid-column:2 / span 1;grid-row:2;justify-self:center" ||
		grid.children["a2"] != "grid-column:3 / span 1;grid-row:2;justify-self:center" ||
		grid.children["c1"] != "grid-column:2 / span 2;grid-row:3;justify-self:center" ||
		grid.children["b1"] != "grid-column:4 / span 1;grid-row:2;justify-self:center" ||
		grid.children["b2"] != "grid-column:5 / span 1;grid-row:2;justify-self:center" {
		t.Errorf("unexpected sub-column styles: %v", grid.children)
	}
}

// The labels of the parts of a picture that is one file stand beside each other under it, those of the next picture too (papers3/0608).
func TestLabelsBesideEachOtherUnderOnePicture(t *testing.T) {
	const unit = 65536
	float, nodes := placedFloat([2]int64{0, 0}, [2]int64{0, 90})
	places := []any{}
	for row, names := range [][]string{{"a1", "a2", "a3"}, {"b1", "b2", "b3"}} {
		for at, name := range names {
			nodes[name] = &paperdoc.Node{ID: name, Type: "paragraph"}
			places = append(places, map[string]any{"node": name, "x_sp": int64(at * 40 * unit), "y_sp": int64(row * 90 * unit), "width_sp": int64(10 * unit),
				"height_sp": int64(8 * unit)})
		}
	}
	float.Children = []string{"a", "a1", "a2", "a3", "b", "b1", "b2", "b3", "caption"}
	if grid := gridOf(float, nodes); grid.style != "" {
		t.Errorf("labels of unknown places have a grid: %q", grid.style)
	}
	float.Semantics.Extra[htmlkit.BlockPlacesKey] = places
	grid := gridOf(float, nodes)
	for child, want := range map[string]string{
		"a": "grid-column:2 / span 3;grid-row:1", "a1": "grid-column:2 / span 1;grid-row:2", "a3": "grid-column:4 / span 1;grid-row:2",
		"b": "grid-column:2 / span 3;grid-row:3", "b2": "grid-column:3 / span 1;grid-row:4", "caption": "grid-row:5",
	} {
		if !strings.HasPrefix(grid.children[child], want) {
			t.Errorf("%s stands at %q, want %q", child, grid.children[child], want)
		}
	}
	// Words wider than their part of the picture make the columns wider.
	for _, place := range places[:3] {
		place.(map[string]any)["width_sp"] = int64(39 * unit)
	}
	if grid := gridOf(float, nodes); !strings.Contains(grid.style, "minmax(0,38.9pt) minmax(0,38.9pt) minmax(0,38.9pt)") {
		t.Errorf("the columns are narrower than their words: %q", grid.style)
	}
}

// A single float_caption at the end of a multi-column band spans all panels (papers/0097), while per-panel captions stay in their column.
func TestWholeBandCaptionsSpanAllColumns(t *testing.T) {
	float, nodes := placedFloat([2]int64{0, 0}, [2]int64{120, 0}, [2]int64{240, 0}, [2]int64{0, 90}, [2]int64{120, 90}, [2]int64{240, 90})
	nodes["cap1"] = &paperdoc.Node{ID: "cap1", Type: "float_caption"}
	nodes["cap2"] = &paperdoc.Node{ID: "cap2", Type: "float_caption"}
	float.Children = []string{"a", "a-text", "b", "b-text", "c", "c-text", "cap1", "d", "d-text", "e", "e-text", "f", "f-text", "cap2"}
	grid := gridOf(float, nodes)
	if grid.children["cap1"] != "grid-row:3" || grid.children["cap2"] != "grid-row:6" {
		t.Errorf("expected whole-band captions at rows 3 and 6, got cap1=%q cap2=%q", grid.children["cap1"], grid.children["cap2"])
	}
	// Two side-by-side minipages with their own captions keep them in their columns.
	pair, pnodes := placedFloat([2]int64{0, 0}, [2]int64{120, 0})
	pnodes["cap1"] = &paperdoc.Node{ID: "cap1", Type: "float_caption"}
	pnodes["cap2"] = &paperdoc.Node{ID: "cap2", Type: "float_caption"}
	pair.Children = []string{"a", "cap1", "b", "cap2"}
	pgrid := gridOf(pair, pnodes)
	if !strings.HasPrefix(pgrid.children["cap1"], "grid-column:2 / span 1;") || !strings.HasPrefix(pgrid.children["cap2"], "grid-column:3 / span 1;") {
		t.Errorf("per-panel captions should stay in their columns: %v", pgrid.children)
	}
}

// A single row of pictures in a paragraph with a wide printed gap (\quad) preserves that gap as column-gap.
func TestSingleRowParagraphKeepsWideGap(t *testing.T) {
	float, nodes := placedFloat([2]int64{0, 0}, [2]int64{110, 0})
	blank := " "
	nodes["row"] = &paperdoc.Node{ID: "row", Type: "paragraph", Content: []*paperdoc.Span{nodes["a"].Content[0], {Type: "text", Text: &blank}, nodes["b"].Content[0]}}
	float.Children = []string{"row", "caption"}
	got := gridOf(float, nodes).children["row"]
	if !strings.Contains(got, "display:grid") || !strings.Contains(got, "column-gap:10.1pt") {
		t.Errorf("expected wide column-gap, got %q", got)
	}
	narrow, nnodes := placedFloat([2]int64{0, 0}, [2]int64{103, 0})
	nnodes["row"] = &paperdoc.Node{ID: "row", Type: "paragraph", Content: []*paperdoc.Span{nnodes["a"].Content[0], {Type: "text", Text: &blank}, nnodes["b"].Content[0]}}
	narrow.Children = []string{"row", "caption"}
	if got := gridOf(narrow, nnodes).children["row"]; got != "" {
		t.Errorf("expected no grid for narrow gap, got %q", got)
	}
}

func TestPictureRowStyleInParagraph(t *testing.T) {
	const pt = 65536
	colW := int64(344 * pt)
	cell := func(id string, l, top, r, bot int64) htmlkit.PictureCell {
		return htmlkit.PictureCell{Children: []string{id}, Place: htmlkit.Place{Left: l * pt, Top: top * pt, Right: r * pt, Bottom: bot * pt}}
	}
	center := "center"
	plain := &paperdoc.Node{Type: "paragraph"}
	centred := &paperdoc.Node{Type: "paragraph", Align: &center}

	// Edge-to-edge pair (A \hfill B): space-between.
	style, room, ok := pictureRowStyle(plain, []htmlkit.PictureCell{cell("a", 0, 10, 58, 40), cell("b", 309, 4, 344, 40)}, colW)
	if !ok || style != "justify-content:space-between" || room != nil {
		t.Errorf("edge-to-edge pair = (%q, %v, %v)", style, room, ok)
	}
	// Centred pair with \qquad (~20pt / 344pt = 5.8%): centered with proportional column-gap.
	style, room, ok = pictureRowStyle(centred, []htmlkit.PictureCell{cell("a", 116, 10, 174, 40), cell("b", 194, 4, 229, 40)}, colW)
	if !ok || style != "justify-content:center;column-gap:5.8%" || room != nil {
		t.Errorf("centred pair = (%q, %v, %v)", style, room, ok)
	}
	// Flush-left pair with 3cm (~85pt / 344pt = 24.7%): flush-left with proportional column-gap.
	style, room, ok = pictureRowStyle(plain, []htmlkit.PictureCell{cell("a", 0, 10, 58, 40), cell("b", 143, 4, 178, 40)}, colW)
	if !ok || style != "column-gap:24.7%" || room != nil {
		t.Errorf("flush-left pair = (%q, %v, %v)", style, room, ok)
	}
	// Ordinary word-space gap (~3pt): untouched.
	if plainStyle, _, plainOK := pictureRowStyle(plain, []htmlkit.PictureCell{cell("a", 0, 10, 58, 40), cell("b", 61, 4, 96, 40)}, colW); plainOK {
		t.Errorf("ordinary space got row style %q", plainStyle)
	}
	// Unequal gaps (A \quad B \hfill C): room wrapper styles.
	style, room, ok = pictureRowStyle(plain, []htmlkit.PictureCell{cell("a", 0, 10, 50, 40), cell("b", 60, 10, 110, 40), cell("c", 294, 10, 344, 40)}, colW)
	if !ok || style != "column-gap:0" || room["a"] != "padding-inline-end:2.9%" || room["b"] != "margin-inline-end:auto" {
		t.Errorf("unequal gaps = (%q, %v, %v)", style, room, ok)
	}
}

// A line across between two rows of pictures is of neither, and rows centred in print are centred on the page (books/0003, Figure 36.3).
func TestRowsOfPicturesWithALineBetween(t *testing.T) {
	float, nodes := placedFloat([2]int64{0, 0}, [2]int64{120, 0}, [2]int64{0, 60}, [2]int64{120, 60})
	all, wide, thin := &paperdoc.Node{ID: "all", Type: "paragraph"}, int64(200*65536), int64(26214)
	line := &paperdoc.Span{Type: "rule", WidthSP: &wide, HeightSP: &thin, DepthSP: new(int64(0))}
	for _, name := range []string{"a", "b", "c", "d"} {
		if name == "c" {
			all.Content = append(all.Content, line)
		}
		all.Content = append(all.Content, nodes[name].Content[0])
	}
	nodes["all"], float.Children = all, []string{"all", "caption"}
	if style := gridOf(float, nodes).children["all"]; !strings.HasPrefix(style, "display:grid") || strings.Contains(style, "align-items") {
		t.Errorf("two rows with a line between: %q", style)
	}
	all.Content[1], all.Content[2] = all.Content[2], all.Content[1]
	if style := gridOf(float, nodes).children["all"]; style != "" {
		t.Errorf("a line inside a row: %q", style)
	}
}
