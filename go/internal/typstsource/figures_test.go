package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Shrunken figures (audit 3): a paragraph holding several images is not
// always one LaTeX row. Stacked full-width panels (papers6/0741's five
// 486pt panels) and wrapped rows (papers6/1281's six 140.4pt subfloats,
// three to a line) were squeezed into one Typst row at a fraction of their
// printed width; a genuine LaTeX row a few percent overfull
// (papers4/1001's two 222.88pt panels) keeps its row.

func TestPanelRowChunksStackedPanelsStandAlone(t *testing.T) {
	widths := []float64{486, 486, 486, 486, 486}
	chunks := panelRowChunks(widths, 506)
	if len(chunks) != 5 {
		t.Fatalf("chunks = %v, want five single-panel rows", chunks)
	}
	for index, chunk := range chunks {
		if len(chunk) != 1 || chunk[0] != index {
			t.Errorf("chunk %d = %v, want panel %d alone", index, chunk, index)
		}
	}
}

func TestPanelRowChunksWrappedRowRepairsToLineLength(t *testing.T) {
	widths := []float64{140.4, 140.4, 140.4, 140.4, 140.4, 140.4}
	chunks := panelRowChunks(widths, 468)
	if len(chunks) != 2 || len(chunks[0]) != 3 || len(chunks[1]) != 3 {
		t.Fatalf("chunks = %v, want two rows of three", chunks)
	}
}

func TestPanelRowChunksGenuineRowIsKept(t *testing.T) {
	widths := []float64{222.88, 222.88}
	chunks := panelRowChunks(widths, 429.11)
	if len(chunks) != 1 || len(chunks[0]) != 2 {
		t.Fatalf("chunks = %v, want the one LaTeX row", chunks)
	}
}

// Five 486pt panels in one paragraph (papers6/0741's stacked subfigures):
// each panel stands in a row of its own at the recorded width, not scaled
// to a fifth of it (92.72pt) in one row.
func TestStackedFullWidthPanelsKeepRecordedWidth(t *testing.T) {
	width := int64(31969935) // 486pt recorded
	rowSpans := []*paperdoc.Span{}
	images := []*paperdoc.Span{}
	for index := range 5 {
		span := panelImage(string(rune('a'+index)), width)
		images = append(images, span)
		rowSpans = append(rowSpans, span, panelText(" ("+string(rune('a'+index))+")"))
	}
	row := panelPara("row", rowSpans...)
	e := seededImages(images...)
	e.page = pageSetup{width: 612, height: 792, left: 49, right: 49, columns: 1}
	blocks, consumed, ok := e.miniPanelBlocks([]*paperdoc.Node{row}, 0, "cap")
	if !ok || consumed != 1 {
		t.Fatalf("blocks ok=%v consumed=%d, want the panel run claimed", ok, consumed)
	}
	block := strings.Join(blocks, "\n")
	if strings.Count(block, "#grid") != 5 {
		t.Fatalf("stacked panels not five rows, grids=%d:\n%s", strings.Count(block, "#grid"), block)
	}
	if !strings.Contains(block, "width: 486.0pt") {
		t.Errorf("panels not at their recorded width:\n%s", block)
	}
	if strings.Contains(block, "92.72pt") {
		t.Errorf("panels shrunk to fit one row:\n%s", block)
	}
}

// Six 0.3\textwidth subfloats in one paragraph (papers6/1281): LaTeX wraps
// them three to a line, so the Typst rows are two rows of three at the
// recorded width, not one row of six at half width.
func TestWrappedSubfloatRowRepairsToTwoRows(t *testing.T) {
	width := int64(9230000) // ~140.29pt recorded
	spans := []*paperdoc.Span{}
	images := []*paperdoc.Span{}
	for index := range 6 {
		span := panelImage(string(rune('a'+index)), width)
		images = append(images, span)
		spans = append(spans, span, panelText(" "))
	}
	row := panelPara("row", spans...)
	e := seededImages(images...)
	blocks, _, ok := e.miniPanelBlocks([]*paperdoc.Node{row}, 0, "cap")
	if !ok {
		t.Fatalf("panel run not claimed")
	}
	block := strings.Join(blocks, "\n")
	if strings.Count(block, "#grid") != 2 {
		t.Fatalf("wrapped subfloats not two rows, grids=%d:\n%s", strings.Count(block, "#grid"), block)
	}
}
