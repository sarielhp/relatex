package html

import (
	"maps"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A cell with a diagonal (\diagbox{Rows}{Columns}) holds two or three small tables that a picture puts into its corners: the names of the
// columns at the upper right, those of the rows at the lower left. The document has them in the order of the source, and one under the
// other they were on the wrong sides (papers3/0587). Their printed places tell the corners; the line between two of them is drawn from
// corner to corner.

const cornerCSS = `[data-corners] { display: grid; grid-template-columns: auto auto; justify-content: space-between; }
[data-corners] > * { min-width: 0; }
[data-corners="lower-left upper-right"] > :nth-child(1), [data-corners^="lower-left upper-left"] > :nth-child(1) { grid-area: 2 / 1; }
[data-corners="lower-left upper-right"] > :nth-child(2), [data-corners="lower-left upper-left upper-right"] > :nth-child(3) { grid-area: 1 / 2; }
[data-corners="lower-left upper-left upper-right"] > :nth-child(2), [data-corners="upper-left lower-right"] > :nth-child(1) { grid-area: 1 / 1; }
[data-corners="upper-left lower-right"] > :nth-child(2) { grid-area: 2 / 2; }
[data-corners="lower-left upper-right"] > :first-child::before, [data-corners="upper-left lower-right"] > :first-child::before { content: ""; position: absolute; inset: 0; z-index: -1; pointer-events: none; }
[data-corners="lower-left upper-right"] > :first-child::before { background: linear-gradient(to top right, transparent calc(50% - .5px), currentColor calc(50% - .5px), currentColor calc(50% + .5px), transparent calc(50% + .5px)); }
[data-corners="upper-left lower-right"] > :first-child::before { background: linear-gradient(to bottom right, transparent calc(50% - .5px), currentColor calc(50% - .5px), currentColor calc(50% + .5px), transparent calc(50% + .5px)); }
`

// cornerSlackSP is how far two labels may stand from touching at the middle of their cell.
const cornerSlackSP = 1024

// labelPlace is where a small table of a cell is printed; top is less than bottom.
type labelPlace struct{ left, right, top, bottom float64 }

// cellCorners names the corner of each label of a cell with a diagonal, in the order of the document; "" for any other cell.
func cellCorners(cell *paperdoc.Cell) string {
	places := []labelPlace{}
	for _, span := range cell.Content {
		if blankSpan(span) {
			continue
		}
		place, ok := labelPlaceOf(span)
		if !ok || !diagboxLabel(span) {
			return ""
		}
		places = append(places, place)
	}
	if len(places) != 2 && len(places) != 3 {
		return ""
	}
	corners := []string{}
	for at, place := range places {
		corners = append(corners, place.corner(places[:at], places[at+1:]))
	}
	switch found := strings.Join(corners, " "); found {
	case "lower-left upper-right", "upper-left lower-right", "lower-left upper-left upper-right":
		return found
	}
	return ""
}

// diagboxLabel tells that a small table is a label of \diagbox, by the commands of the package in the description of its column.
func diagboxLabel(span *paperdoc.Span) bool {
	preamble, _ := span.Grid.Extra["native_preamble"].(string)
	return strings.Contains(preamble, `\diagbox@insep`)
}

// corner is where a label stands among the others of its cell: wholly over or under one of them, and left or right of one. A given width
// lets labels reach over each other sideways.
func (l labelPlace) corner(before, behind []labelPlace) string {
	vertical, horizontal := map[string]bool{}, map[string]bool{}
	for _, other := range slices.Concat(before, behind) {
		switch {
		case l.bottom <= other.top+cornerSlackSP:
			vertical["upper"] = true
		case l.top >= other.bottom-cornerSlackSP:
			vertical["lower"] = true
		}
		switch {
		case l.left < other.left-cornerSlackSP && l.right < other.right-cornerSlackSP:
			horizontal["left"] = true
		case l.left > other.left+cornerSlackSP && l.right > other.right+cornerSlackSP:
			horizontal["right"] = true
		}
	}
	if len(vertical) != 1 || len(horizontal) != 1 {
		return ""
	}
	return slices.Collect(maps.Keys(vertical))[0] + "-" + slices.Collect(maps.Keys(horizontal))[0]
}

// labelPlaceOf is where a small table of one column is printed.
func labelPlaceOf(span *paperdoc.Span) (labelPlace, bool) {
	if span == nil || span.Type != "table_grid" || span.Grid == nil || span.Grid.ColumnCount == nil || *span.Grid.ColumnCount != 1 {
		return labelPlace{}, false
	}
	fragments, _ := span.Grid.Extra["native_fragments"].([]any)
	if len(fragments) != 1 {
		return labelPlace{}, false
	}
	fragment, _ := fragments[0].(map[string]any)
	rows, _ := fragment["rows"].([]any)
	place := labelPlace{}
	for at, value := range rows {
		row, _ := value.(map[string]any)
		origin, _ := row["origin_sp"].([]any)
		if len(origin) != 2 {
			return labelPlace{}, false
		}
		numbers := [5]float64{}
		for index, given := range [5]any{origin[0], origin[1], row["width"], row["height"], row["depth"]} {
			number, ok := numberOf(given)
			if !ok {
				return labelPlace{}, false
			}
			numbers[index] = number
		}
		own := labelPlace{numbers[0], numbers[0] + numbers[2], numbers[1], numbers[1] + numbers[3] + numbers[4]}
		if at == 0 {
			place = own
		}
		place = labelPlace{min(place.left, own.left), max(place.right, own.right), min(place.top, own.top), max(place.bottom, own.bottom)}
	}
	return place, len(rows) > 0
}

// cornersAttr marks the content of a cell with a diagonal.
func cornersAttr(cell *paperdoc.Cell) string {
	if corners := cellCorners(cell); corners != "" {
		return ` data-corners="` + corners + `"`
	}
	return ""
}
