package tables

// rowEdge is a horizontal rule printed between two logical rows: after is the row above it (an
// index into the logical rows), from and to its extent in the rows' own coordinates.
type rowEdge struct {
	after    int64
	from, to float64
}

// crossingCut is a \multirow cell cutAtCrossingRules shortened: the span it had and the logical row it now ends at.
type crossingCut struct {
	cell          *GridCell
	before, after int64
}

// cutAtCrossingRules ends a \multirow cell at a horizontal rule printed across all its columns
// inside its span. \multirow reserves nothing: a span longer than its group (a \multirow{9} over
// eight rows before an \hline) lowers its text past a rule that a grid can only keep as an edge
// between rows; the rows it no longer spans keep their own (empty) cells (fourth cohort 1159).
func cutAtCrossingRules(cells []*GridCell, fragments []*NativeFragment, boundaries []int64) []crossingCut {
	edges := ruleEdges(fragments)
	cuts := []crossingCut{}
	for _, cell := range cells {
		row, span := cell.Row, cell.Rowspan
		column := cell.Column
		left := float64(boundaries[column])
		right := float64(boundaries[min(column+cell.Colspan, int64(len(boundaries)-1))])
		for _, edge := range edges {
			if row <= edge.after && edge.after < row+span-1 && edge.from <= left+2 && edge.to >= right-2 {
				span = edge.after - row + 1
			}
		}
		if span != cell.Rowspan {
			cuts = append(cuts, crossingCut{cell: cell, before: cell.Rowspan, after: row + span - 1})
		}
		cell.Rowspan = span
	}
	return cuts
}

// ruleEdges are the native horizontal rules outside rows, each at the row edge nearest to it, as
// the layout check reads them.
func ruleEdges(fragments []*NativeFragment) []rowEdge {
	edges := []rowEdge{}
	for _, fragment := range fragments {
		rows := fragment.Rows
		for _, rule := range fragment.Rules {
			rect := rule.RectSP
			if truthy(rule.Math) || truthy(rule.InRow) ||
				number(rect[2]) < number(rect[3]) || interruptedAt(rows, number(rect[1])+float64(number(rect[3])/2.0)) {
				continue
			}
			if edge, ok := nearestEdge(rows, rect); ok {
				edges = append(edges, edge)
			}
		}
	}
	return edges
}

func nearestEdge(rows []*NativeRow, rect []any) (rowEdge, bool) {
	center := number(rect[1]) + float64(float64(number(rect[3])/2.0))
	var native *NativeRow
	after, best := int64(0), 0.0
	for _, row := range rows {
		if row.RowIndex == nil {
			continue
		}
		top := rowTop(row)
		bottom := top + number(row.Height) + number(row.Depth)
		index := *row.RowIndex
		if distance := abs(top - center); native == nil || distance < best {
			native, after, best = row, index-1, distance
		}
		if distance := abs(bottom - center); distance < best {
			native, after, best = row, index, distance
		}
	}
	if native == nil || after < 0 {
		return rowEdge{}, false
	}
	from := number(rect[0]) - number(fetchIndex(native.OriginSP, 0))
	return rowEdge{after: after, from: from, to: from + number(rect[2])}, true
}

// interruptedAt reports whether a horizontal rule centred at center sits where the printed table breaks off: the
// rows printed just above and below it (in the fragment's print order) are not consecutive logical rows, or one
// side has no row. A longtable prints its foot and, on the next page, its repeated head between two body rows; the
// grid is logical (those rows belong to their own sections), so a \multirow spans the rows TeX declared across the
// break and a rule there ends no cell (papers/0161).
func interruptedAt(rows []*NativeRow, center float64) bool {
	var above, below *NativeRow
	for _, row := range rows {
		if row.RowIndex == nil {
			continue
		}
		top := rowTop(row)
		bottom := top + number(row.Height) + number(row.Depth)
		if bottom <= center+2 && (above == nil || top > rowTop(above)) {
			above = row
		}
		if top >= center-2 && (below == nil || top < rowTop(below)) {
			below = row
		}
	}
	return above == nil || below == nil || *below.RowIndex != *above.RowIndex+1
}

func rowTop(row *NativeRow) float64 {
	return number(row.OriginSP[len(row.OriginSP)-1])
}
