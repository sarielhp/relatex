package typsttables

import (
	"math"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// wholeDashes joins the half dashes with which arydshln begins and ends a dashed line to that line: they are painted as short
// solid rules, one gap away from it, and without them the line stopped short of the table's edges.
func wholeDashes(cell *paperdoc.Cell, segments []tablemodel.RuleSegment, layout *tablemodel.Layout) []tablemodel.RuleSegment {
	width := cellWidth(cell, layout)
	if width <= 0 {
		return segments
	}
	kept := []tablemodel.RuleSegment{}
	taken := map[int]bool{}
	for _, line := range segments {
		if line.Axis == "horizontal" && line.Look.Style == "dashed" && line.Look.HasGapSP {
			for at, end := range segments {
				taken[at] = extendDashes(&line, end, spPoints(line.Look.GapSP)/width) || taken[at]
			}
		}
		kept = append(kept, line)
	}
	result := kept[:0]
	for at, segment := range kept {
		if !taken[at] {
			result = append(result, segment)
		}
	}
	return result
}

// extendDashes makes a dashed line reach over a half dash one gap (a share of the cell's width) before or after it.
func extendDashes(line *tablemodel.RuleSegment, end tablemodel.RuleSegment, gap float64) bool {
	const slack = 1e-3
	if end.Look.Style != "" || end.Axis != line.Axis || end.Side != line.Side || end.Look.Color != line.Look.Color ||
		math.Abs(spPoints(end.OffsetSP)-spPoints(line.OffsetSP)) > 0.05 || math.Abs(spPoints(end.ThicknessSP)-spPoints(line.ThicknessSP)) > 0.05 {
		return false
	}
	before := rubynum.Float(line.Start) - rubynum.Float(end.End)
	after := rubynum.Float(end.Start) - rubynum.Float(line.End)
	switch {
	case math.Abs(before-gap) <= slack:
		line.Start = end.Start
	case math.Abs(after-gap) <= slack:
		line.End = end.End
	default:
		return false
	}
	return true
}
