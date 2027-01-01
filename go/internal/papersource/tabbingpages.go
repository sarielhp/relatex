package papersource

import (
	"maps"
	"slices"
	"strconv"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// A tabbing that TeX breaks over pages or columns keeps its tab stops: its lines are levelled together, each measured
// from the left edge of the text column it stands in.

// tabbingRun is the lines of one tabbing that go down one column of one page, measured from the column's left edge.
type tabbingRun struct {
	lines  []*tabbingLine
	page   int64
	column int64
	// width is the column's width; 0 where the page's geometry is not recorded.
	width int64
}

// left is where the run's leftmost line starts.
func (run *tabbingRun) left() int64 {
	return slices.MinFunc(run.lines, func(a, b *tabbingLine) int { return int(a.left - b.left) }).left
}

// continuedBy tells the run of the next column or page. Without two recorded columns, lines that start a third of the
// column further in or out stand in columns the geometry does not name (multicols), and are levelled by themselves.
func (run *tabbingRun) continuedBy(next *tabbingRun) bool {
	later := next.page > run.page || next.page == run.page && next.column > run.column
	return later && run.width > 0 && 3*apart(next.left(), run.left()) < run.width
}

// joinRuns puts the runs of each tabbing that continue one another together.
func joinRuns(runs []*tabbingRun) []*tabbingRun {
	joined := []*tabbingRun{}
	open := map[[2]int64]*tabbingRun{}
	for _, run := range runs {
		key := [2]int64{int64(run.lines[0].group), run.lines[0].box}
		if whole := open[key]; whole != nil && whole.continuedBy(run) {
			whole.lines = append(whole.lines, run.lines...)
			whole.page, whole.column = run.page, run.column
			continue
		}
		open[key] = run
		joined = append(joined, run)
	}
	return joined
}

// textColumns are the left edges of the document's text columns.
type textColumns struct {
	geometry *paperdoc.PageGeometry
	printed  map[int64]string
}

// newTextColumns reads the page geometry and its later changes from the collector's records.
func newTextColumns(records []map[string]any, numbers []reading.PageNumberRecord) *textColumns {
	columns := &textColumns{printed: map[int64]string{}}
	var geometry map[string]any
	deltas := []any{}
	for _, record := range records {
		switch {
		case record["kind"] != "page":
		case record["type"] == "geometry":
			geometry = maps.Clone(record)
		case record["type"] == "geometry_delta":
			deltas = append(deltas, record)
		}
	}
	if geometry != nil {
		geometry["deltas"] = deltas
		columns.geometry = paperdoc.PageGeometryFromMap(geometry)
	}
	for _, number := range numbers {
		columns.printed[number.Page] = number.Printed
	}
	return columns
}

// texInch is the inch TeX sets the page's origin in from the paper's edges, in sp.
const texInch = 4736287

// place moves the run's lines to their distance from the column they stand in, and names the column.
func (columns *textColumns) place(run *tabbingRun) {
	g := columns.geometry
	if g == nil || g.TextWidthSP == nil || g.OddSideMarginSP == nil {
		return
	}
	edge := texInch + *g.OddSideMarginSP
	if g.TwoSide != nil && *g.TwoSide && g.EvenSideMarginSP != nil && columns.even(run.page) {
		edge = texInch + *g.EvenSideMarginSP
	}
	if g.HOffsetSP != nil {
		edge += *g.HOffsetSP
	}
	width, two := columns.shape(run.page)
	if two && g.ColumnSepSP != nil {
		step := (width + *g.ColumnSepSP) / 2
		width = step - *g.ColumnSepSP
		if run.left() > edge+step-*g.ColumnSepSP/2 {
			run.column, edge = 1, edge+step
		}
	}
	run.width = width
	for _, line := range run.lines {
		line.left, line.right = line.left-edge, line.right-edge
		for i := range line.parts {
			line.parts[i].left -= edge
			line.parts[i].right -= edge
		}
	}
}

// shape is the page's text width and whether it is set in two columns.
func (columns *textColumns) shape(page int64) (int64, bool) {
	g := columns.geometry
	width, two := *g.TextWidthSP, g.TwoColumn != nil && *g.TwoColumn
	for _, delta := range g.Deltas {
		if delta.Page != nil && *delta.Page > page { // the record names the first page set so
			continue
		}
		if delta.TextWidthSP != nil {
			width = *delta.TextWidthSP
		}
		if delta.TwoColumn != nil {
			two = *delta.TwoColumn
		}
	}
	return width, two
}

// even tells a left-hand page: by its printed number, else by its place in the document.
func (columns *textColumns) even(page int64) bool {
	if number, err := strconv.ParseInt(columns.printed[page], 10, 64); err == nil {
		page = number
	}
	return page%2 == 0
}
