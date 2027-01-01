package typstinline

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// offTheLineSP is how far, in scaled points (1 pt), the lines two pictures of a row are recorded on may be apart in print.
const offTheLineSP = 1 << 16

// picturesAsPlaced are the spans of a paragraph of a float, the pictures of each row at their printed heights. A picture is recorded with what of
// it is below its own line, and a minipage puts that line elsewhere: a picture turned by -90 degrees hung below its row (books/0003, Figure 36.3).
// Only a paragraph of nothing but pictures and rules is changed: words between pictures stand on the recorded line.
func picturesAsPlaced(ctx *core.Ctx, ownerID string, spans []*paperdoc.Span) []*paperdoc.Span {
	places := htmlkit.PicturePlaces(ctx.Doc.Nodes[ctx.Parents.Of(ownerID)])
	if len(places) == 0 || slices.ContainsFunc(spans, func(span *paperdoc.Span) bool { return !pictureOrRoom(span, places) }) {
		return spans
	}
	placed := slices.Clone(spans)
	var row []int
	for index, span := range spans {
		if span.Type != "image" {
			continue
		}
		if len(row) > 0 && !besideIn(places, spans[row[len(row)-1]], span) {
			levelRow(placed, row, places)
			row = nil
		}
		row = append(row, index)
	}
	levelRow(placed, row, places)
	return placed
}

// pictureOrRoom is whether the span is a picture with a printed place, a rule or a blank.
func pictureOrRoom(span *paperdoc.Span, places map[string]htmlkit.Place) bool {
	if span == nil || span.Type == "rule" || blankTextSpan(span) {
		return span != nil
	}
	if span.Type != "image" || span.ID == nil {
		return false
	}
	_, ok := places[*span.ID]
	return ok
}

// levelRow gives the pictures of a row that are recorded on different lines the depth they have below the foot of the row.
func levelRow(spans []*paperdoc.Span, row []int, places map[string]htmlkit.Place) {
	if len(row) < 2 {
		return
	}
	var lines, feet []int64
	for _, index := range row {
		foot := places[*spans[index].ID].Bottom
		feet = append(feet, foot)
		if depth := spans[index].DepthSP; depth != nil {
			foot -= *depth
		}
		lines = append(lines, foot)
	}
	if slices.Max(lines)-slices.Min(lines) <= offTheLineSP {
		return
	}
	for at, index := range row {
		raised := *spans[index]
		raised.DepthSP = new(feet[at] - slices.Max(feet))
		spans[index] = &raised
	}
}

// besideIn is whether the second picture is printed at the right of the first, in one row with it.
func besideIn(places map[string]htmlkit.Place, first, second *paperdoc.Span) bool {
	one, other := places[*first.ID], places[*second.ID]
	return other.Left >= one.Right-offTheLineSP && other.Top < one.Bottom && one.Top < other.Bottom
}

// sharedColumns finds a table whose columns share out the width of the text.
var sharedColumns = regexp.MustCompile(`columns: \([^()]*\dfr[,)]`)

// tablesInRow is the grid of the tables of a float's paragraph that are printed beside each other; "" for any other paragraph, and for tables
// that share out the width of the text themselves. Those are given as they are written already: a note is written with its first call only, so
// no table may be written twice.
func tablesInRow(ctx *core.Ctx, env core.Env, ownerID string, spans []*paperdoc.Span) (row string, written map[*paperdoc.Span]run) {
	tables := htmlkit.TablesBeside(ctx.Doc.Nodes[ctx.Parents.Of(ownerID)], spans, ctx.Doc.Nodes)
	if len(tables) == 0 {
		return "", nil
	}
	cells := make([]string, len(tables))
	written = map[*paperdoc.Span]run{}
	for index, table := range tables {
		written[table] = inlineRun(ctx, env, table, ownerID, 0)
		cells[index] = "[" + written[table].text + "]"
	}
	if slices.ContainsFunc(cells, sharedColumns.MatchString) {
		return "", written
	}
	return "#grid(columns: (" + strings.Repeat("auto, ", len(tables)) + "), align: center + horizon, " + strings.Join(cells, ", ") + ")", written
}
