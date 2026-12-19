package alttext

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

func TestRankUsesOnlyThePicturesOwnCell(t *testing.T) {
	doc := figureDocument()
	left := span(doc, "p2")
	right := maps.Clone(left)
	right["id"] = "another"
	grid := tablefixture.Grid([][]tablefixture.Cell{{{Text: "(a) Before"}, {Text: "(b) After"}, {Text: "Private sibling"}}}, nil)
	cells := grid["cells"].([]any)
	for i, picture := range []map[string]any{left, right} {
		cell := cells[i].(map[string]any)
		cell["content"] = append([]any{picture}, cell["content"].([]any)...)
	}
	doc["nodes"].(map[string]any)["p2"].(map[string]any)["content"] = []any{tablefixture.Span("images", grid)}
	q, _, sidecar := qualityFixture(t, "disk")
	q.FigureKey, q.AllowUpload = "disk", true
	if err := os.Mkdir(filepath.Join(q.Product, "figs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(q.Product, "figs/disk.png"), pngBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	q.Assess = func(prompt, _ string, f *figdesc.Figure) (string, error) {
		label, answer := "(a) Before", adequate
		if f.IDs[0] == "another" {
			label, answer = "(b) After", wrongTrend
		}
		if f.Panel.Count != 2 || f.Panel.Subcaption != label || !strings.Contains(prompt, label) || strings.Contains(prompt, "Private sibling") {
			t.Errorf("wrong cell context for %s: %+v", f.IDs[0], f.Panel)
		}
		return answer, nil
	}
	rank := func() Ranking { return q.Rank(figdesc.Occurrences("../../..", doc), sidecar) }
	first := rank()
	if first.Requests != 2 || len(first.Rows) != 2 || first.Rows[0].Position != 2 || first.Rows[0].Issue != "misleading" {
		t.Fatalf("distinct panels were conflated: %+v", first)
	}
	q.AllowUpload = false
	label := cells[1].(map[string]any)["content"].([]any)[1].(map[string]any)
	label["text"] = "(b) Later"
	after := rank()
	if after.Cached != 1 || after.Rows[0].Issue != "pending" || after.Rows[0].PlacementID == first.Rows[0].PlacementID {
		t.Errorf("changed cell kept earlier assessment or link: %+v", after)
	}
}

func TestRankIgnoresAdditionalPrintsOfOneTableHeader(t *testing.T) {
	doc := figureDocument()
	grid := tablefixture.Grid([][]tablefixture.Cell{{{Text: "Heading"}}, {{Text: "Value"}}}, nil)
	grid["cells"].([]any)[0].(map[string]any)["content"] = []any{span(doc, "p2")}
	fragments := grid["native_fragments"].([]any)
	first := fragments[0].(map[string]any)["rows"].([]any)[0]
	for _, page := range []int64{2, 3} {
		fragments = append(fragments, map[string]any{"page": page, "rows": []any{first}})
	}
	grid["native_fragments"] = fragments
	doc["nodes"].(map[string]any)["p2"].(map[string]any)["content"] = []any{tablefixture.Span("images", grid)}
	q := QualityReview{FigureKey: "disk"}
	report := q.Rank(figdesc.Occurrences("../../..", doc), &figdesc.Sidecar{})
	if report.Ranked != 1 || len(report.Rows) != 1 || report.Rows[0].PlacementID != "" {
		t.Errorf("one header produced extra findings: %+v", report)
	}
}

func TestRankUsesTheMatchingCaptionWithinOneFloat(t *testing.T) {
	for _, order := range [][]any{{"p2", "c1", "p5", "c2"}, {"c1", "p2", "c2", "p5"}} {
		doc := figureDocument()
		nodes := doc["nodes"].(map[string]any)
		nodes["f1"].(map[string]any)["children"] = order
		nodes["c2"] = map[string]any{"type": "float_caption", "children": []any{"p6"}}
		nodes["p6"] = map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "Figure 2: The plot."}}}
		doc["block_order"] = []any{"p1", "p2", "p3", "p4", "p5", "p6"}
		images := figdesc.Occurrences("../../..", doc)
		got := QualityReview{}.Rank(images, &figdesc.Sidecar{})
		if len(got.Rows) != 2 || got.Rows[0].Caption != "Figure 1: The disk." || got.Rows[1].Caption != "Figure 2: The plot." ||
			images[0].Panel.Count != 1 || images[1].Panel.Count != 1 || strings.Contains(images[1].Context, "→1←") {
			t.Errorf("shared caption, citation or panel numbers for %v: %+v", order, got.Rows)
		}
	}
}
