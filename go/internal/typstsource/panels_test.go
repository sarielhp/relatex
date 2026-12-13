package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Subfigure panels (papers4/1035, papers3/0557): Typst sets an image as a block
// of its own, so panels written inline stacked one image per line. They are
// written in a grid at the widths the model records, subcaptions kept.

func panelText(value string) *paperdoc.Span {
	return &paperdoc.Span{Type: "text", Text: &value}
}

func panelImage(asset string, widthSP int64) *paperdoc.Span {
	return &paperdoc.Span{Type: "image", Asset: &asset, WidthSP: &widthSP}
}

func panelPara(id string, spans ...*paperdoc.Span) *paperdoc.Node {
	return &paperdoc.Node{ID: id, Type: "paragraph", Content: spans}
}

// seededImages is an exporter whose image files are already written, so image()
// names them without an asset store (the materialisation is not under test).
func seededImages(spans ...*paperdoc.Span) *exporter {
	e := &exporter{writtenImages: map[string]string{}}
	for _, span := range spans {
		key, err := canonjson.Marshal([]any{*span.Asset, span.Placement})
		if err != nil {
			panic(err)
		}
		e.writtenImages[string(key)] = "figs/" + *span.Asset + ".svg"
	}
	return e
}

// A row paragraph (papers4/1035 Fig. 1): images with their "(a)" subcaptions in
// one paragraph is one grid row at the recorded widths (52.72pt here).
func TestSubfigureRowParagraphIsOneGridRow(t *testing.T) {
	width := int64(3468276)
	row := panelPara("row",
		panelText(" "), panelImage("a", width), panelText(" (a)"),
		panelImage("b", width), panelText(" "), panelText("(b)"),
		panelImage("c", width), panelText(" (c)"))
	e := &exporter{}
	rows, consumed, ok := e.panelRows([]*paperdoc.Node{row}, 0, "")
	if !ok || consumed != 1 || len(rows) != 1 || len(rows[0]) != 3 {
		t.Fatalf("rows = %v, consumed %d, ok %v", rows, consumed, ok)
	}
	for _, panel := range rows[0] {
		if panel.width != 52.72 {
			t.Errorf("panel width = %v, want the recorded 52.72pt", panel.width)
		}
	}
	images := []*paperdoc.Span{}
	for _, span := range row.Content {
		if span.Type == "image" {
			images = append(images, span)
		}
	}
	e.writtenImages = seededImages(images...).writtenImages
	grid := e.panelGrid(rows[0])
	for _, want := range []string{
		"#grid(columns: (52.72pt, 52.72pt, 52.72pt,), column-gutter: 6pt,",
		"(a)", "(b)", "(c)",
	} {
		if !strings.Contains(grid, want) {
			t.Errorf("grid missing %q:\n%s", want, grid)
		}
	}
}

// In a two-column setup a column float's panels pack into the column width, not the
// text width (four 107.51pt panels are two rows of two in a 251pt IEEE column, one
// row of four only in a wide float spanning both columns).
func TestLonePanelsPackIntoTheColumn(t *testing.T) {
	width := int64(7071904)
	parts := []*paperdoc.Node{}
	for index := range 4 {
		parts = append(parts,
			panelPara(string(rune('a'+index)), panelImage("img", width)),
			panelPara("cap", panelText("(a) caption")))
	}
	page := pageSetup{width: 612, height: 792, left: 49, right: 49, columns: 2, gutter: 12}
	nodes := map[string]*paperdoc.Node{"float1": {ID: "float1", Type: "figure_float"}}
	parents := map[string]string{}
	for _, part := range parts {
		nodes[part.ID] = part
		parents[part.ID] = "float1"
	}
	e := &exporter{nodes: nodes, parents: parents, page: page}
	rows, _, ok := e.panelRows(parts, 0, "")
	if !ok || len(rows) != 2 || len(rows[0]) != 2 || len(rows[1]) != 2 {
		t.Fatalf("column rows = %d, ok %v; want two rows of two", len(rows), ok)
	}
	// A wide float's panels (its image recorded wider than a column) pack to the text width.
	wide := int64(516 * 65536)
	nodes["float1"].Children = []string{"wide1"}
	nodes["wide1"] = &paperdoc.Node{ID: "wide1", Type: "paragraph", Content: []*paperdoc.Span{{Type: "image", WidthSP: &wide}}}
	parents[parts[0].ID] = "float1"
	rows, _, ok = e.panelRows(parts, 0, "")
	if !ok || len(rows) != 1 {
		t.Fatalf("wide float rows = %d, ok %v; want one row at the text width", len(rows), ok)
	}
}

// Lone image paragraphs with a subcaption paragraph after each (papers3/0557's
// 2x2 subfigures, 107.51pt each): consecutive panels pack into a row of the
// text width instead of stacking.
func TestLoneSubfigurePanelsPackIntoARow(t *testing.T) {
	width := int64(7071904)
	parts := []*paperdoc.Node{}
	for index, caption := range []string{"(a) Free-flow: 18", "(b) Free-flow: 17", "(c) Free-flow: 27", "(d) Free-flow: 67"} {
		parts = append(parts,
			panelPara(string(rune('a'+index)), panelImage("img", width)),
			panelPara("cap", panelText(caption)))
	}
	rows, consumed, ok := (&exporter{}).panelRows(parts, 0, "")
	if !ok || consumed != 8 || len(rows) != 1 || len(rows[0]) != 4 {
		t.Fatalf("rows = %v, consumed %d, ok %v", rows, consumed, ok)
	}
	for _, panel := range rows[0] {
		if panel.caption == nil {
			t.Errorf("panel lost its subcaption paragraph")
		}
		if panel.width != 107.51 {
			t.Errorf("panel width = %v, want the recorded 107.51pt", panel.width)
		}
	}
}

// An image wider than the text width (papers4/1035's width=\linewidth figures
// at 514.07pt) is set to its block's width; a narrower one keeps its width.
func TestWideImageFitsTheTextWidth(t *testing.T) {
	wide := panelImage("wide", 33_700_000)
	e := seededImages(wide)
	if out := e.image(wide); !strings.Contains(out, "width: 100%") {
		t.Errorf("wide image not fitted:\n%s", out)
	}
	narrow := panelImage("narrow", 3468276)
	e = seededImages(narrow)
	if out := e.image(narrow); !strings.Contains(out, "width: 52.72pt") {
		t.Errorf("narrow image resized:\n%s", out)
	}
	if got := e.imageWidthPt(wide); got != textWidthPt {
		t.Errorf("fitted width = %v, want the text width %vpt", got, textWidthPt)
	}
}
