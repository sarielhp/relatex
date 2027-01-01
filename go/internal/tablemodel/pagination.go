package tablemodel

import "slices"

// The rows a longtable sets again at every page break are pagination, like running heads: a page that flows shows
// each head and foot once (decision 088, amendment 7; the tagged PDF makes the copies artifacts, pdftag/repeats.go). A page here is a column
// of it where the table goes on in the next column (pagecolumns.go).

// The roles of a longtable's rows outside its body.
const (
	roleBody       = "body"
	roleCaption    = "caption"
	roleFirstHead  = "first_head"
	roleRepeatHead = "repeat_head"
	roleRepeatFoot = "repeat_foot"
)

// WithoutPagination are the rows of a table's display that a flowing page shows, in the page's order. Left out are the later
// prints of a row of the head, the foot or the caption; the head of the pages after the first, when the first page has another
// head that names the columns or this one does not name them either; the caption that comes with that head; and the foot
// the last page does not print ("continued on the next page"). A foot of every page is shown once, at the table's end; names of
// columns that stand in the later head alone are shown behind what the first page has over the body.
func WithoutPagination(display []DisplayRow) []DisplayRow {
	firstHead, named := HeadOfLaterPages(display), false
	for _, entry := range display {
		named = named || entry.Role == roleFirstHead && namesColumns(entry)
	}
	content, names, foot := []DisplayRow{}, []DisplayRow{}, []DisplayRow{}
	captioned, headed := false, -1 // the table has a caption over it; how many rows of content stand over its body
	for index, entry := range display {
		above := entry.Role == roleCaption && aboveBody(display, index)
		switch {
		case !ofBody(entry) && entry.Occurrence > 0,
			entry.Role == roleRepeatHead && firstHead && (named || !namesColumns(entry)),
			entry.Role == roleRepeatFoot && !endsTable(display, entry.Row),
			above && captioned && ofLaterHead(display, index):
			continue
		case ofBody(entry) && headed < 0:
			headed = len(content)
			content = append(content, entry)
		case entry.Role == roleRepeatFoot:
			foot = append(foot, entry)
		case entry.Role == roleRepeatHead && firstHead:
			names = append(names, entry)
		default:
			content = append(content, entry)
		}
		captioned = captioned || above
	}
	if headed < 0 {
		headed = len(content)
	}
	return append(slices.Insert(content, headed, names...), foot...)
}

// HeadOfLaterPages reports whether the repeated head is of the pages after the first alone, as the first page has a head of its own (rows, a
// caption, a line or nothing).
func HeadOfLaterPages(display []DisplayRow) bool {
	return len(display) > 0 && !slices.ContainsFunc(display, func(entry DisplayRow) bool {
		return entry.Role == roleRepeatHead && samePart(entry, display[0])
	})
}

// namesColumns: a row of a head with two written cells or more; a line across the table ("continued") names nothing.
func namesColumns(entry DisplayRow) bool {
	written := 0
	for _, cell := range entry.Cells {
		written += boolCount(!blankCell(cell))
	}
	return written >= 2
}

// ofLaterHead: the caption at index is one of the head set at every page break, not one the author set in the body where a page
// happens to begin: rows of that head follow it, or it is printed again.
func ofLaterHead(display []DisplayRow, index int) bool {
	caption := display[index]
	for _, entry := range display[index+1:] {
		if entry.Row == caption.Row {
			return true
		}
	}
	for _, entry := range display[index+1:] {
		if entry.Role != roleCaption || !samePart(entry, caption) {
			return entry.Role == roleRepeatHead && samePart(entry, caption)
		}
	}
	return false
}

// ofBody: a row without a role is one of the body.
func ofBody(entry DisplayRow) bool { return entry.Role == "" || entry.Role == roleBody }

// endsTable: the last page the table is on prints the row.
func endsTable(display []DisplayRow, row int) bool {
	last := display[len(display)-1]
	return slices.ContainsFunc(display, func(entry DisplayRow) bool { return entry.Row == row && samePart(entry, last) })
}

// aboveBody: no row of the body stands above the row at index on its page.
func aboveBody(display []DisplayRow, index int) bool {
	for before := index - 1; before >= 0 && samePart(display[before], display[index]); before-- {
		if ofBody(display[before]) {
			return false
		}
	}
	return true
}
