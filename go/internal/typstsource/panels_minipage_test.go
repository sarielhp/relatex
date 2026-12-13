package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Minipage/subfigure panels as the model records them (papers5/1553,
// papers6/0360 Fig. 1, papers/1174 Figs. 3-4, papers/0097): widths and
// texts below are the stored document's (sp values as recorded).

// A row paragraph followed by the subcaption paragraph holding both
// panels' subcaptions (papers5/1553 Fig. 2, the process minipages):
// each subcaption is split from the shared paragraph under its image.
func TestMinipageRowWithSubcaptionParagraph(t *testing.T) {
	width := int64(10223460) // 155.41pt recorded
	row := panelPara("row", panelImage("p1", width), panelText(" "), panelImage("p2", width))
	subs := panelPara("subs",
		panelText("(a)"), panelText(" Initial grid ridge points detection step, green circles are grid ridge points."),
		panelText(" "), panelText("(b)"), panelText(" The next set of points to check for ridges."))
	e := seededImages(row.Content[0], row.Content[2])
	blocks, consumed, ok := e.miniPanelBlocks([]*paperdoc.Node{row, subs}, 0, "cap")
	if !ok || consumed != 2 || len(blocks) != 1 {
		t.Fatalf("blocks = %v, consumed %d, ok %v", blocks, consumed, ok)
	}
	block := blocks[0]
	if !strings.Contains(block, "#grid(columns: (155.41pt, 155.41pt,), column-gutter: 6pt,") {
		t.Errorf("row not gridded at recorded widths:\n%s", block)
	}
	a, b := strings.Index(block, "(a)"), strings.Index(block, "(b)")
	p1, p2 := strings.Index(block, "p1.svg"), strings.Index(block, "p2.svg")
	if !(p1 >= 0 && p1 < a && a < p2 && p2 < b) {
		t.Errorf("subcaptions not under their panels (p1=%d a=%d p2=%d b=%d):\n%s", p1, a, p2, b, block)
	}
}

// A subcaption holding its own parentheticals (papers5/1553 Fig. 2's (c)):
// "(blue)" and "(black)" inside the (c) text are no subcaption markers;
// only the next label in sequence, (d), opens the second panel's segment.
func TestMinipageSubcaptionParentheticalsAreNoMarkers(t *testing.T) {
	width := int64(10223460)
	row := panelPara("row", panelImage("p3", width), panelText(" "), panelImage("p4", width))
	subs := panelPara("subs",
		panelText("(c)"), panelText(" New grid ridges (blue), new points to check (black) and previously checked points."),
		panelText(" "), panelText("(d)"), panelText(" The resulting LCS."))
	e := seededImages(row.Content[0], row.Content[2])
	blocks, consumed, ok := e.miniPanelBlocks([]*paperdoc.Node{row, subs}, 0, "cap")
	if !ok || consumed != 2 || len(blocks) != 1 {
		t.Fatalf("blocks = %v, consumed %d, ok %v", blocks, consumed, ok)
	}
	block := blocks[0]
	blue, d, p4 := strings.Index(block, "(blue)"), strings.Index(block, "(d)"), strings.Index(block, "p4.svg")
	if !(blue > 0 && p4 > blue && d > p4) {
		t.Errorf("parenthetical split the (c) subcaption (blue=%d p4=%d d=%d):\n%s", blue, p4, d, block)
	}
}

// A trailing "(a) (b)" after a row's last image (papers5/1553's dg2d
// minipages): the markers belong to the first and second panels, not
// both to the last.
func TestMinipageRowTrailingSubcaptionsRedistribute(t *testing.T) {
	width := int64(12524070) // 190.39pt recorded
	row := panelPara("row",
		panelImage("d1", width), panelText(" "), panelImage("d2", width),
		panelText(" (a)"), panelText(" "), panelText("(b)"))
	e := seededImages(row.Content[0], row.Content[2])
	blocks, consumed, ok := e.miniPanelBlocks([]*paperdoc.Node{row}, 0, "cap")
	if !ok || consumed != 1 || len(blocks) != 1 {
		t.Fatalf("blocks = %v, consumed %d, ok %v", blocks, consumed, ok)
	}
	block := blocks[0]
	a, b := strings.Index(block, "(a)"), strings.Index(block, "(b)")
	d1, d2 := strings.Index(block, "d1.svg"), strings.Index(block, "d2.svg")
	if !(d1 >= 0 && d1 < a && a < d2 && d2 < b) {
		t.Errorf("trailing subcaptions not redistributed (d1=%d a=%d d2=%d b=%d):\n%s", d1, a, d2, b, block)
	}
}

// Two lone 0.5\linewidth subfigures of a figure* (papers6/0360 Fig. 1,
// 260.79pt recorded each, the document's widest image 523pt): against the
// LaTeX text width they are one row, scaled to the Typst text width in
// the grid, instead of stacking one per line.
func TestMinipageLonePanelsOfWideFloatFormOneScaledRow(t *testing.T) {
	width := int64(17155054) // 260.79pt recorded
	parts := []*paperdoc.Node{
		panelPara("ia", panelImage("al", width)),
		panelPara("ca", panelText("(a)")),
		panelPara("ib", panelImage("qq", width)),
		panelPara("cb", panelText("(b)")),
	}
	e := seededImages(parts[0].Content[0], parts[2].Content[0])
	e.document = &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"wide": panelPara("wide", panelImage("full", 34310108)),
	}}
	blocks, consumed, ok := e.miniPanelBlocks(parts, 0, "cap")
	if !ok || consumed != 4 || len(blocks) != 1 {
		t.Fatalf("blocks = %v, consumed %d, ok %v", blocks, consumed, ok)
	}
	block := blocks[0]
	if strings.Count(block, "#grid") != 1 || !strings.Contains(block, "(a)") || !strings.Contains(block, "(b)") {
		t.Errorf("lone panels not one row with their subcaptions:\n%s", block)
	}
}

// One figure* float holding two captioned minipage columns (papers/1174
// Figs. 3-4): each column is its image over "(a) Intel" "(b) AMD" over its
// caption, the columns side by side; the first caption prints under its
// column instead of running into the subcaptions.
func TestMinipageMultiCaptionFloatColumns(t *testing.T) {
	imgA := panelImage("covA", 15913781) // 241.92pt recorded
	imgB := panelImage("covB", 16908361) // 257.04pt recorded
	capText := panelPara("cap3-text", panelText("Figure 3. Code coverage transition over 48 hours."))
	parts := []*paperdoc.Node{
		panelPara("ia", imgA),
		panelPara("sa1", panelText("(a)"), panelText(" Intel")),
		panelPara("sb1", panelText("(b)"), panelText(" AMD")),
		{ID: "cap3", Type: "float_caption", Children: []string{"cap3-text"}},
		panelPara("ib", imgB),
		panelPara("sa2", panelText("(a)"), panelText(" Intel")),
		panelPara("sb2", panelText("(b)"), panelText(" AMD")),
	}
	e := seededImages(imgA, imgB)
	e.nodes = map[string]*paperdoc.Node{"cap3-text": capText}
	blocks, consumed, ok := e.miniPanelBlocks(parts, 0, "cap4")
	if !ok || consumed != len(parts) || len(blocks) != 1 {
		t.Fatalf("blocks = %v, consumed %d, ok %v", blocks, consumed, ok)
	}
	block := blocks[0]
	if !strings.Contains(block, "Figure 3. Code coverage transition") {
		t.Errorf("interior caption lost or run in:\n%s", block)
	}
	if strings.Count(block, "(a)") < 2 || strings.Count(block, "(b)") < 2 {
		t.Errorf("subcaptions lost:\n%s", block)
	}
	if !(strings.Index(block, "covA.svg") < strings.Index(block, "Figure 3.") && strings.Index(block, "Figure 3.") < strings.Index(block, "covB.svg")) {
		t.Errorf("columns not side by side with caption under first:\n%s", block)
	}
}

// Two captioned pairs stacked in one float (papers/0097): each segment is
// as wide as the float, so the segments stack with the first caption
// under its image, whole.
func TestMinipageStackedCaptionSegments(t *testing.T) {
	width := int64(15500000) // ~236pt recorded
	capText := panelPara("cap1-text", panelText("Figure 1. First pair."))
	parts := []*paperdoc.Node{
		panelPara("ia", panelImage("a", width)),
		{ID: "cap1", Type: "float_caption", Children: []string{"cap1-text"}},
		panelPara("ib", panelImage("b", width)),
	}
	e := seededImages(parts[0].Content[0], parts[2].Content[0])
	e.nodes = map[string]*paperdoc.Node{"cap1-text": capText}
	blocks, consumed, ok := e.miniPanelBlocks(parts, 0, "cap2")
	if !ok || consumed != 3 || len(blocks) != 3 {
		t.Fatalf("blocks = %v, consumed %d, ok %v", blocks, consumed, ok)
	}
	if !strings.Contains(strings.Join(blocks, "\n"), "Figure 1. First pair.") {
		t.Errorf("interior caption lost:\n%v", blocks)
	}
}

// A float paragraph opening with a parenthetical ("(blue) points ...") is
// caption text, not a subcaption: only a letter, number or roman label opens one.
func TestMinipageSubcapParagraphNeedsSequenceLabel(t *testing.T) {
	e := seededImages()
	cases := map[string]bool{
		"(a) Initial grid":    true,
		"(A) Initial grid":    true,
		"(i) First":           true,
		"(1) First":           true,
		"(blue) points shown": false,
		"(b) next label":      true,
		"(ii) next label":     true,
		"(see above) caption": false,
	}
	for text, want := range cases {
		if got := e.miniSubcapPara(panelPara("p", panelText(text))); got != want {
			t.Errorf("miniSubcapPara(%q) = %v, want %v", text, got, want)
		}
	}
}
