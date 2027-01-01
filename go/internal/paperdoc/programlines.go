package paperdoc

import (
	"strings"
	"unicode"
)

// The lines of an algorithm. TeX sets each at an indentation that says what it belongs to; a paragraph's text has no trace
// of it, so the paragraph carries it as program_lines, one for each of its forced lines.

// ProgramLine is where TeX set a line of an algorithm, measured from the algorithm's leftmost line.
type ProgramLine struct {
	// IndentSP is the left edge of the line's words.
	IndentSP int64
	// NumberSP is the left edge of the line number, whose text has NumberLength characters; nil for a line without one.
	NumberSP     *int64
	NumberLength int64
	// Bars are the upright rules beside the line, the outermost first.
	Bars []ProgramBar
}

// ProgramBar is the piece beside one line of the upright rule along a block of an algorithm. Foot is set on the block's
// last line when the rule ends in a tick.
type ProgramBar struct {
	AtSP int64
	Foot bool
}

// maxTick is the length of a rule that can be a tick, and minBar the height of one that can be the bar of a block.
const (
	maxTick = 10 * 65536
	minBar  = 6 * 65536
)

// BlockBar reports the upright rule algorithm2e draws beside a block: a thin rule taller than the letters that reaches
// below the line. The sides of a frame stand on it.
func BlockBar(span *Span) bool {
	width, tall, ok := ruleSize(span)
	return ok && tall >= minBar && width*4 < tall && *span.DepthSP > 0
}

// BlockTick reports the short flat rule algorithm2e draws at the foot of a bar.
func BlockTick(span *Span) bool {
	width, tall, ok := ruleSize(span)
	return ok && tall*4 < width && width <= maxTick
}

func ruleSize(span *Span) (width, tall int64, ok bool) {
	if span.Type != "rule" || span.WidthSP == nil || span.HeightSP == nil || span.DepthSP == nil {
		return 0, 0, false
	}
	width, tall = *span.WidthSP, *span.HeightSP+*span.DepthSP
	return width, tall, width > 0 && tall > 0
}

// ForcedLines are the lines of a content list, each with the forced break that ends it.
func ForcedLines(content []*Span) [][]*Span {
	lines, start := [][]*Span{}, 0
	for at, span := range content {
		if span.LineBreak {
			lines, start = append(lines, content[start:at+1]), at+1
		}
	}
	if start < len(content) || len(lines) == 0 {
		lines = append(lines, content[start:])
	}
	return lines
}

// BlankSpan reports a span that prints nothing: a break or blank text.
func BlankSpan(span *Span) bool {
	return span.Type == "text" && (span.LineBreak || span.Text == nil || strings.TrimFunc(*span.Text, unicode.IsSpace) == "")
}

// EdgeRules are the bars and ticks of a line of an algorithm that stand before its words (they open a block with this line)
// and behind them (bars open a block with the next line, ticks end one with this line).
func EdgeRules(line []*Span) (before, behind []*Span) {
	first, last := 0, len(line)
	for ; first < last && (BlankSpan(line[first]) || BlockBar(line[first]) || BlockTick(line[first])); first++ {
		if line[first].Type == "rule" {
			before = append(before, line[first])
		}
	}
	for ; last > first && (BlankSpan(line[last-1]) || line[last-1].Type == "rule"); last-- {
		if BlockBar(line[last-1]) || BlockTick(line[last-1]) {
			behind = append(behind, line[last-1])
		}
	}
	if first == len(line) { // a line of rules alone ends the block before it
		return nil, before
	}
	return before, behind
}

func programLinesFromMap(f *fields) []ProgramLine {
	rows := sliceOf[map[string]any](f, "program_lines")
	lines := make([]ProgramLine, len(rows))
	for at, row := range rows {
		g := newFields(row)
		lines[at] = ProgramLine{NumberSP: take[int64](g, "number_sp")}
		if indent := take[int64](g, "indent_sp"); indent != nil {
			lines[at].IndentSP = *indent
		}
		if length := take[int64](g, "number_length"); length != nil {
			lines[at].NumberLength = *length
		}
		for _, bar := range sliceOf[map[string]any](g, "bars") {
			at64, _ := bar["at_sp"].(int64)
			lines[at].Bars = append(lines[at].Bars, ProgramBar{AtSP: at64, Foot: bar["foot"] == true})
		}
	}
	if len(lines) == 0 {
		return nil
	}
	return lines
}

func programLineList(lines []ProgramLine) []any {
	result := make([]any, len(lines))
	for at, line := range lines {
		entry := map[string]any{"indent_sp": line.IndentSP}
		if line.NumberSP != nil {
			entry["number_sp"], entry["number_length"] = *line.NumberSP, line.NumberLength
		}
		bars := make([]any, len(line.Bars))
		for index, bar := range line.Bars {
			bars[index] = map[string]any{"at_sp": bar.AtSP}
			if bar.Foot {
				bars[index] = map[string]any{"at_sp": bar.AtSP, "foot": true}
			}
		}
		if len(bars) > 0 {
			entry["bars"] = bars
		}
		result[at] = entry
	}
	return result
}

// minFrame is the least width of a rule across the lines: a rule above or below an algorithm, or a side of its frame.
const minFrame = 72 * 65536

// AcrossRule reports a flat rule as wide as lines are.
func AcrossRule(span *Span) bool {
	width, tall, ok := ruleSize(span)
	return ok && tall*4 < width && width >= minFrame
}

// ProgramFrame is the four rules of the frame around an algorithm (algorithm2e's boxed style) set in one paragraph: two
// across and two upright ones of one size at the paragraph's edges; nil without a frame.
func ProgramFrame(content []*Span) []*Span {
	across, sides := []*Span{}, []*Span{}
	add := func(span *Span) bool {
		width, tall, ok := ruleSize(span)
		switch {
		case AcrossRule(span):
			across = append(across, span)
		case ok && tall >= minBar && width*4 < tall && *span.DepthSP == 0:
			sides = append(sides, span)
		default:
			return BlankSpan(span)
		}
		return true
	}
	first := 0
	for first < len(content) && add(content[first]) {
		first++
	}
	for last := len(content) - 1; last > first && add(content[last]); last-- {
		continue
	}
	if len(across) != 2 || len(sides) != 2 || *across[0].WidthSP != *across[1].WidthSP || *sides[0].HeightSP != *sides[1].HeightSP {
		return nil
	}
	return append(across, sides...)
}
