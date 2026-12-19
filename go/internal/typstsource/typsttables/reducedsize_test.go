package typsttables

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// sizeTestHost prints a cell's spans as their text (Table's only use of the renderer here).
type sizeTestHost struct {
	core.Renderer
}

func (sizeTestHost) Inline(_ *core.Ctx, spans []*paperdoc.Span, _ string, _ int, _ core.Env) string {
	parts := []string{}
	for _, span := range spans {
		if span.Text != nil {
			parts = append(parts, *span.Text)
		}
	}
	return strings.Join(parts, " ")
}

func sizedSpan(text string, sizeSP int64) *paperdoc.Span {
	return &paperdoc.Span{Type: "text", Text: &text, Style: &paperdoc.Style{SizeSP: &sizeSP}}
}

// sizeDoc is a document whose body is two long 10pt paragraphs beside six short
// 8pt caption spans: by spans the captions are the commonest size, by characters
// the paragraphs are (the measure the writer's body size comes from).
func sizeDoc() *paperdoc.Document {
	long := strings.Repeat("body words ", 40)
	nodes := map[string]*paperdoc.Node{
		"p1": {Content: []*paperdoc.Span{sizedSpan(long, 10*65536)}},
		"p2": {Content: []*paperdoc.Span{sizedSpan(long, 10*65536)}},
	}
	caption := &paperdoc.Node{}
	for range 6 {
		caption.Content = append(caption.Content, sizedSpan("TABLE I", 8*65536))
	}
	nodes["c"] = caption
	return &paperdoc.Document{Nodes: nodes}
}

// sizeGrid is a two-column auto (non-wrapping) grid whose cells record sizeSP.
func sizeGrid(sizeSP int64) *paperdoc.Grid {
	// 100pt recorded, well inside the text width: not a table tableFit fits.
	grid := &paperdoc.Grid{Extra: map[string]any{"width_sp": int64(100 * 65536)}}
	columns := int64(2)
	grid.ColumnCount = &columns
	for column := range int64(2) {
		cell := paperdoc.CellFromMap(map[string]any{
			"id": "c", "row": int64(0), "column": column, "rowspan": int64(1), "colspan": int64(1), "wrap": false,
			"width_sp": int64(50 * 65536), "height_sp": int64(6 * 65536), "depth_sp": int64(0), "padding_sp": int64(3 * 65536),
		})
		cell.Content = []*paperdoc.Span{sizedSpan("831,667.58", sizeSP)}
		grid.Cells = append(grid.Cells, cell)
	}
	return grid
}

func sizeCtx(document *paperdoc.Document) *core.Ctx {
	ctx := core.New(core.DocFacts{Document: document}, sizeTestHost{})
	ctx.Page.TextSize = pagesetup.DocumentTextSize(document)
	return ctx
}

// A top-level auto-column table LaTeX set smaller than the body (\footnotesize, IEEEtran's
// tables) prints at the same share of the Typst body: at the body size its columns ran past
// the width LaTeX printed it at (case 20261216-wide-table). The body is read by characters,
// so many short caption spans do not make the 8pt cells body-sized.
func TestTableSmallerThanBodyPrintsItsSize(t *testing.T) {
	got := Table(sizeCtx(sizeDoc()), core.Env{}, sizeGrid(8*65536))
	if !strings.Contains(got, "#set text(size: 7.97pt)") {
		t.Errorf("8pt table in a 10pt body printed no 7.97pt size:\n%s", got)
	}
}

// A table at the body size, or larger, keeps the body size (no wrapper, never grown);
// cells whose characters are mostly body-sized or larger keep it however many small marks they carry,
// and a nested grid and a document recording no body size print no size of their own.
func TestTableNotSmallerThanBodyKeepsBodySize(t *testing.T) {
	ctx := sizeCtx(sizeDoc())
	for _, sizeSP := range []int64{10 * 65536, 12 * 65536} {
		if got := Table(ctx, core.Env{}, sizeGrid(sizeSP)); strings.Contains(got, "#set text(size:") {
			t.Errorf("%dsp table printed a size:\n%s", sizeSP, got)
		}
	}
	if got := Table(ctx, core.Env{TableDepth: 1}, sizeGrid(8*65536)); strings.Contains(got, "#set text(size:") {
		t.Errorf("nested 8pt grid printed a size:\n%s", got)
	}
	// An author row: long 12pt names beside more one-letter 8pt marks reads 12pt, by characters.
	authors := sizeGrid(12 * 65536)
	for _, cell := range authors.Cells {
		for range 3 {
			cell.Content = append(cell.Content, sizedSpan("1", 8*65536))
		}
	}
	if got := Table(ctx, core.Env{}, authors); strings.Contains(got, "#set text(size:") {
		t.Errorf("12pt names with 8pt marks printed a size:\n%s", got)
	}
	bare := sizeCtx(&paperdoc.Document{Nodes: map[string]*paperdoc.Node{}})
	if got := Table(bare, core.Env{}, sizeGrid(8*65536)); strings.Contains(got, "#set text(size:") {
		t.Errorf("no recorded body, yet a size:\n%s", got)
	}
}

// mixedGrid is a sizeGrid whose cells also carry text at a second size: share of the characters at
// sizeSP is about 10/(10+extra).
func mixedGrid(sizeSP, otherSP int64, extra string) *paperdoc.Grid {
	grid := sizeGrid(sizeSP)
	for _, cell := range grid.Cells {
		cell.Content = append(cell.Content, sizedSpan(extra, otherSP))
	}
	return grid
}

// A grid set in one size prints it even with a few marks at another (10 of 11 characters at 8pt); a
// grid whose sizes are mixed, an author block of 12pt names and longer 8pt affiliations (10 of 16
// characters at 8pt), keeps the body size: at the commonest size its names would print small.
func TestReducedSizeNeedsOneSize(t *testing.T) {
	ctx := sizeCtx(sizeDoc())
	if got := Table(ctx, core.Env{}, mixedGrid(8*65536, 6*65536, "*")); !strings.Contains(got, "#set text(size: 7.97pt)") {
		t.Errorf("8pt grid with a 6pt mark printed no 7.97pt size:\n%s", got)
	}
	if got := Table(ctx, core.Env{}, mixedGrid(8*65536, 12*65536, "J. Doe")); strings.Contains(got, "#set text(size:") {
		t.Errorf("mixed 8pt/12pt author grid printed a size:\n%s", got)
	}
}
