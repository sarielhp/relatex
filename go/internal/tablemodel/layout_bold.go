package tablemodel

import (
	"strings"

	"github.com/sarielhp/relatex/internal/stylemodel"
)

// A bold first row (decision 111, the author's decision 2): a table without a declared head or a
// rule that sets one apart, whose first row is visually its header: every cell of it with text
// sets all of its text bold, most of its written cells have text (not formulas alone), and fewer
// than half of the body's text cells are bold. The row is then the header row, an inference the
// accessibility report records (HeaderBold). The acceptance reads the same rule on its own
// (lib/relatex/table_header_rows.rb).

// boldHeaderRows is [0] when the first row is a bold header over a body that is not bold; a bold title over the
// whole table leaves the head open to the bold row of labels under it.
func (l *Layout) boldHeaderRows() []int {
	if l.Model.Data.RowCount < 2 || l.Model.Data.ColumnCount < 2 {
		return nil
	}
	if l.Model.Data.RowCount > 2 && l.titleRow(0, 1) && l.boldHead(1) {
		return leading(2)
	}
	if l.boldHead(0) {
		return leading(1)
	}
	return nil
}

// boldHead: the rows down to last are bold over a body that is not.
func (l *Layout) boldHead(last int64) bool {
	headText, headBold, headWritten := 0, 0, 0
	bodyText, bodyBold := 0, 0
	for _, cell := range l.Model.Data.Cells {
		weight := cellWeight(cell)
		if cell.Row > last {
			bodyText += boolCount(weight != weightNone)
			bodyBold += boolCount(weight == weightBold)
			continue
		}
		headWritten += boolCount(!blankCell(cell))
		headText += boolCount(weight != weightNone)
		headBold += boolCount(weight == weightBold)
	}
	return headText > 0 && headBold == headText && headText*2 >= headWritten && bodyText > 0 && bodyBold*2 < bodyText
}

// The weight of a cell's text: none (no written text), bold (all of it bold) or regular.
const (
	weightNone = iota
	weightBold
	weightRegular
)

func cellWeight(cell *Cell) int {
	weight := weightNone
	for _, span := range cell.Content {
		if span.Type != "text" || strings.TrimSpace(span.Text) == "" {
			continue
		}
		if !boldSeries(span) {
			return weightRegular
		}
		weight = weightBold
	}
	return weight
}

// boldWeight is the least weight that reads as bold (semibold, NFSS sb).
const boldWeight = 600

// boldSeries: the span's font series is a bold one (sb, b, bx, eb, ub and their widths).
func boldSeries(span InlineSpan) bool {
	return stylemodel.Weights[span.Series] >= boldWeight
}

func boolCount(value bool) int {
	if value {
		return 1
	}
	return 0
}
