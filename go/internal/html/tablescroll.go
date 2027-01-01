package html

import (
	"fmt"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// outerRules is how far a table's rules reach out of its box on each side: a rule on the table's
// edge is centered there, and booktabs' first and last rules stand clear of their rows.
type outerRules map[string]htmlkit.Edge

// add widens a side to hold a rule whose center line lies centerSP inside that side of the table.
func (o outerRules) add(scale htmlkit.TableScale, side string, centerSP, thicknessSP any, style string) {
	o[side] = o[side].Widest(scale.RuleOverhang(centerSP, thicknessSP, style))
}

// roomBelow is the room below a table in its scroll box, as in the style sheet.
var roomBelow = htmlkit.Room(0.25)

// scrollWrap is the box a table wider than the page scrolls in. A scroll container clips at its
// padding box, and would cut off the outer rules (and scroll to the lowest); so it is padded by
// what they need, and moved back by the pixels of rules on the table's edge, which leaves the table
// and the text around it in place. The distance of a rule that stands clear of the rows stays, as
// in the PDF: the rule would run through a line of text or a table right above. The top margin
// takes back both the top and the bottom pixels, and the box is shifted down by the latter: the
// negative margins of two tables in a row would collapse into one. Below the rules the box has the room it has without any
// (.table-scroll): the letters of the last row may reach a little below it, and the box scrolled up and down (papers3/0596).
func (o outerRules) scrollWrap(markup string) string {
	if len(o) == 0 {
		return `<div class="table-scroll">` + markup + `</div>`
	}
	room := func(side string) htmlkit.Edge {
		if edge, ok := o[side]; ok {
			return edge.Clearance()
		}
		return htmlkit.Edge{}
	}
	top, right, bottom, left := room("top"), room("right"), room("bottom"), room("left")
	return fmt.Sprintf(`<div class="table-scroll" style="position:relative;top:%s;padding:%s %s %s %s;margin:%s %s 0 %s">`,
		bottom.Kept().CSS(), top.CSS(), right.CSS(), bottom.Plus(roomBelow).CSS(), left.CSS(),
		top.Plus(bottom).Kept().Negative().CSS(), right.Negative().CSS(), left.Negative().CSS()) + markup + `</div>`
}

// hold widens every side to hold another table's rules, those of a table in one of the cells: the
// pixels it is moved back by.
func (o outerRules) hold(inner outerRules) {
	for side, edge := range inner {
		o[side] = o[side].Widest(edge.Kept())
	}
}

// classicOuterRules are the outer rules of a classic grid (tableRule).
func (p *Paper) classicOuterRules(grid *tablemodel.ClassicGrid) outerRules {
	result := outerRules{}
	if p.pixelTables {
		return result
	}
	scale := p.tableScale()
	for _, border := range grid.HorizontalBorders {
		half := rubynum.Fdiv(border.Height, 2.0)
		switch {
		case equalValues(border.AfterRow, int64(0)):
			result.add(scale, "top", rubynum.Mul(half, int64(-1)), border.Height, "")
		case equalValues(border.AfterRow, int64(len(grid.Rows))):
			result.add(scale, "bottom", half, border.Height, "")
		}
	}
	for _, row := range grid.Rows {
		result.addVertical(scale, row)
	}
	return result
}

// addVertical adds a classic row's vertical rules at the table's left and right.
func (o outerRules) addVertical(scale htmlkit.TableScale, row []*tablemodel.ClassicCell) {
	for column, cell := range row {
		for _, border := range cell.Borders {
			center := rubynum.Add(border.X, rubynum.Fdiv(border.Width, 2.0))
			if column == 0 && rubynum.Float(center) < rubynum.Float(cell.WidthSP)/2 {
				o.add(scale, "left", center, border.Width, "")
			} else if column == len(row)-1 {
				o.add(scale, "right", rubynum.Sub(cell.WidthSP, center), border.Width, "")
			}
		}
	}
}

// richOuterRules are the outer rules of a rich table as displayed (richTableRule). Painted areas
// do not count: they end at the table's box.
func (p *Paper) richOuterRules(layout *tablemodel.Layout, display []tablemodel.DisplayRow) outerRules {
	result := outerRules{}
	if p.pixelTables || len(display) == 0 {
		return result
	}
	scale := p.tableScale()
	last, columns := display[len(display)-1].Row, len(layout.ColumnWidths)
	for index, entry := range display {
		for _, cell := range entry.Cells {
			outer := map[string]bool{"top": index == 0, "left": cell.Column == 0,
				"bottom": int(cell.Row+cell.Rowspan)-1 == last, "right": int(cell.Column+cell.Colspan) == columns}
			for _, rule := range layout.RulesFor(cell) {
				record := rule.BrowserRecord()
				side := fetchString(record, "side")
				if rule.AreaFill || !outer[side] {
					continue
				}
				style, _ := record["style"].(string)
				result.add(scale, side, inwardOffset(record), fetch(record, "thickness_sp"), style)
			}
		}
	}
	return result
}

// inwardOffset is how far a rich rule's center line lies inside the side it is placed from.
func inwardOffset(rule map[string]any) float64 {
	offset := rubynum.Float(fetch(rule, "offset_sp"))
	if side := fetchString(rule, "side"); side == "bottom" || side == "right" {
		return -offset
	}
	return offset
}
