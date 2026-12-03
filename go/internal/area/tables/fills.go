package tables

import "regexp"

// fillColor is a fill's colour as the collector records it.
var fillColor = regexp.MustCompile(`\A#[0-9a-f]{6}\z`)

// cellFills are the colortbl fills of a table's cells (\cellcolor, \rowcolor, \columncolor,
// \rowcolors): the colour of each cell's last area fill in paint order, by cell id. colortbl
// paints a column's, then a row's, then a cell's own colour over each other; the PDF shows the
// last one. The collector gives such a leader its colour and its cell; a fill of an empty cell
// under a \multirow names no cell and colours nothing. Only a leader of running height and depth
// (colortbl's \vrule, as tall as the row) is one: soul's \hl leader behind a word is not.
func (e *rich) cellFills(table any) map[string]string {
	fills := map[string]string{}
	for _, event := range e.events {
		if event.Type != "rule" || event.Rule == nil {
			continue
		}
		rule := event.Rule
		if !rule.HasColor || !rule.HasCell || !fillColor.MatchString(rule.Color) ||
			!equalValues(rule.Table, table) || !isAreaFillRule(rule) || !runningLeader(rule) {
			continue
		}
		fills[key(rule.Cell)] = rule.Color
	}
	return fills
}

// runningLeader: a leader rule of running height and depth, as tall as its row.
func runningLeader(rule *NativeRule) bool {
	return truthy(rule.NativeLeader) && equalValues(rule.Height, int64(runningSize)) &&
		equalValues(rule.Depth, int64(runningSize))
}

// withFill gives a grid cell the fill painted behind it, if any.
func withFill(cell *GridCell, fills map[string]string) *GridCell {
	if fill, ok := fills[key(cell.SourceCell)]; ok {
		cell.Fill = fill
	}
	return cell
}
