package typstfloats

import (
	"encoding/json"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/typstsource/typstinline"
	"github.com/sarielhp/relatex/internal/typstsource/typsttables"
	"math"
	"strconv"
	"strings"
)

// rowTolerancePt is how far the first baselines of two tables of one printed row may differ.
const rowTolerancePt = 2.0

// tableGutterPt is the room between two tables of one printed row.
const tableGutterPt = 8.0

func gridsOf(row []placedGrid) []*paperdoc.Grid {
	grids := make([]*paperdoc.Grid, len(row))
	for index, table := range row {
		grids[index] = table.grid
	}
	return grids
}

func pointLengths(widths []float64) []string {
	lengths := make([]string, len(widths))
	for index, width := range widths {
		lengths[index] = strtext.FormatPoints(strtext.RubyRound(width))
	}
	return lengths
}

// placedGrid is a table span with where the PDF printed its first glyph.
type placedGrid struct {
	grid   *paperdoc.Grid
	x, y   float64
	sizePt float64
}

// tableRows writes a paragraph of tables alone (minipages of tabulars side by side) in the rows
// the PDF printed them in: stacked, papers6/0788's operator tables ran 1231 glyphs off the page.
// False for any other paragraph, or when no two tables share a printed row.
func tableRows(ctx *core.Ctx, env core.Env, part *paperdoc.Node) (string, bool) {
	if part.Type != "paragraph" || ctx.Labels.Own(part.ID) != "" {
		return "", false
	}
	rows, ok := printedRows(part)
	if !ok {
		return "", false
	}
	outputs := []string{}
	size := 0.0
	for _, row := range rows {
		cells, columns := []string{}, strconv.Itoa(len(row))
		rooms := typsttables.RoomsBeside(ctx, env, gridsOf(row), tableGutterPt)
		if rooms != nil {
			columns = "(" + strings.Join(pointLengths(rooms), ", ") + ")"
		}
		for index, table := range row {
			inner := env
			if rooms != nil {
				inner.TableRoomPt = rooms[index]
			}
			cells = append(cells, "["+typstinline.Table(ctx, inner, table.grid)+"]")
			size = max(size, table.sizePt)
		}
		outputs = append(outputs, "#align(center, grid(columns: "+columns+
			", column-gutter: 8pt, align: top, "+strings.Join(cells, ", ")+"))")
	}
	body := strings.Join(outputs, "\n")
	if size > 0 && size < ctx.Page.TextSize {
		body = "#block[#set text(size: " + strtext.FormatPoints(strtext.RubyRound(size)) + ")\n" + body + "]"
	}
	return body, true
}

// printedRows groups the paragraph's tables into printed rows: a table starts a new row unless
// its first baseline is level with the row's and it stands further right.
func printedRows(part *paperdoc.Node) ([][]placedGrid, bool) {
	rows := [][]placedGrid{}
	shared := false
	for _, span := range part.Content {
		if span.Type == "text" && strings.TrimSpace(strtext.PtrText(span.Text)) == "" {
			continue
		}
		if span.Type != "table_grid" || span.Grid == nil {
			return nil, false
		}
		table, ok := placeGrid(span.Grid)
		if !ok {
			return nil, false
		}
		if len(rows) > 0 {
			last := rows[len(rows)-1]
			if math.Abs(table.y-last[0].y) <= rowTolerancePt && table.x > last[len(last)-1].x {
				rows[len(rows)-1] = append(last, table)
				shared = true
				continue
			}
		}
		rows = append(rows, []placedGrid{table})
	}
	return rows, shared
}

// spNumber reads a decoded JSON number.
func spNumber(value any) (float64, bool) {
	switch number := value.(type) {
	case float64:
		return number, true
	case int:
		return float64(number), true
	case canonjson.Float:
		return float64(number), true
	case int64:
		return float64(number), true
	case json.Number:
		parsed, err := number.Float64()
		return parsed, err == nil
	}
	return 0, false
}

// placeGrid reads the baseline and size of the grid's first recorded glyph.
func placeGrid(grid *paperdoc.Grid) (placedGrid, bool) {
	fragments, _ := grid.Extra["native_fragments"].([]any)
	if len(fragments) == 0 {
		return placedGrid{}, false
	}
	fragment, _ := fragments[0].(map[string]any)
	glyphs, _ := fragment["glyphs"].([]any)
	if len(glyphs) == 0 {
		return placedGrid{}, false
	}
	glyph, _ := glyphs[0].(map[string]any)
	at, _ := glyph["baseline_sp"].([]any)
	if len(at) != 2 {
		return placedGrid{}, false
	}
	x, xOK := spNumber(at[0])
	y, yOK := spNumber(at[1])
	size, _ := spNumber(glyph["size_sp"])
	return placedGrid{grid: grid, x: geometry.SPToBP(x), y: geometry.SPToBP(y), sizePt: geometry.SPToBP(size)}, xOK && yOK
}
