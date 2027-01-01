package html

import (
	"fmt"
	"math"

	"github.com/sarielhp/relatex/internal/tablemodel"
)

// turnedCell sets the text of a rich cell that the print turned (\rotatebox) at its angle: the cell has the height of the turned text and the
// column its printed width, and the words stay text in their place of the reading order. content and style are those of the level
// text and are kept for every other cell, and where cells give way to the page (a list as wide as it, Markdown).
func (p *Paper) turnedCell(records *tablemodel.TableRecords, cell map[string]any, content, style string) (string, string) {
	turn := records.TurnOf(cell)
	if !turn.Turned() || !p.growingColumns() {
		return content, style
	}
	scale := p.tableScale()
	left, bottom, right, top := turn.Bounds()
	// The point the text was turned about stands on the baseline of the row, in a row no higher than a line one em below its top, or as far
	// below the top of the cell as the turned text needs.
	base := top
	if lead := records.PlaceOf(cell).LeadSP; lead > 0 {
		base = lead
	} else if fetchOr(cell, "rowspan", int64(1)) == int64(1) && turn.Lines == 1 {
		base = max(top, turn.Line)
	}
	wrapping := "nowrap"
	if cell["wrap"] == true && turn.Lines > 1 {
		wrapping = "normal;width:" + scale.Length(turn.Width)
	}
	// The corner of the level text, and from it the point it is turned about.
	corner := turn.Start - left
	box := fmt.Sprintf(`<div data-join="turned" style="position:absolute;left:%s;top:%s;transform:rotate(%.2fdeg);transform-origin:%s %s;line-height:%s;white-space:%s">`,
		p.turnedPlace(records, cell, corner, right-left), scale.Length(base-turn.Above), -turn.Angle*180/math.Pi,
		scale.Length(-turn.Start), scale.Length(turn.Above), scale.Length(turn.Line), wrapping)
	return box + content + "</div>", style + ";position:relative;height:" + scale.Length(base-bottom)
}

// turnedPlace is the left end of the level text in the content of its cell: corner is its distance from the left end of the turned text, width
// the width of that one, which stands in the cell as its alignment says. The content has the space beside it the cell records
// (SideSpace), which the turned text does not need.
func (p *Paper) turnedPlace(records *tablemodel.TableRecords, cell map[string]any, corner, width float64) string {
	scale := p.tableScale()
	left, right := records.SideSpace(cell)
	padding, _ := numberOf(cell["padding_sp"])
	switch tablemodel.HorizontalAlignment(records.RecordCell(fetchString(cell, "id"))) {
	case "left":
		return scale.Length(padding - left + corner)
	case "right":
		return fmt.Sprintf("calc(100%% + %s)", scale.Length(right-padding-width+corner))
	}
	return fmt.Sprintf("calc(50%% + %s)", scale.Length(float64((right-left)/2)-float64(width/2)+corner))
}
