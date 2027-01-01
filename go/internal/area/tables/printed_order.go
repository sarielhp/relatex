package tables

import "slices"

// printedOrder is the native rows as a reader meets them: page by page, on a page column by
// column from the left, in a column top down. A longtable that breaks at the foot of the left
// column of a two-column page goes on at the head of the right one, higher on the page than the
// rows before it (papers6/1382).
func printedOrder(rows []*NativeRow) []*NativeRow {
	sorted := slices.Clone(rows)
	slices.SortStableFunc(sorted, func(a, b *NativeRow) int {
		if order := compareNumbers(a.Page, b.Page); order != 0 {
			return order
		}
		return compareNumbers(fetchIndex(a.OriginSP, 0), fetchIndex(b.OriginSP, 0))
	})
	column := map[*NativeRow]int{}
	start, right := 0, 0.0
	for at, row := range sorted {
		left := number(fetchIndex(row.OriginSP, 0))
		if at > 0 && (!equalValues(row.Page, sorted[at-1].Page) || left >= right) {
			start = at
		}
		if start == at {
			right = left
		}
		right = max(right, left+number(row.Width))
		column[row] = start
	}
	slices.SortStableFunc(sorted, func(a, b *NativeRow) int {
		if order := column[a] - column[b]; order != 0 {
			return order
		}
		return compareLists(rowOrder(a), rowOrder(b))
	})
	return sorted
}
