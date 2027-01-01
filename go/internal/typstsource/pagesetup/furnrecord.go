package pagesetup

import (
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Recorded furniture (W3): the collector marks what LaTeX's output routine packs around the
// page body (\@outputpage: the head and the foot) and records it as page decoration rows,
// one per packed line, with its page and text (frontpage.Decoration, source
// "latex-outputpage"). Which layout lines are furniture is read from those rows, not from
// the margins and gap heuristics: a layout line is recorded furniture when its text is the
// text of one or more of its page's rows, in their recorded order, each row used once
// (both texts NFKC, white space removed: the layout's words carry no spaces). The head is
// the recorded lines matched from the page top down, the foot those from its bottom up;
// the text block's top and bottom are then read without them (furnBodyPages).
//
// A document without decoration rows has no record to read: its furniture and margins come
// from the layout alone, as before (furniture.go's gates), so documents whose collector
// output predates the record, or whose rows did not bind, keep their derivation.

// furnOutputPageSource is the decoration source of the output routine's head and foot;
// the other sources (acmart's copyright block, a background) stand inside or behind the
// page body.
const furnOutputPageSource = "latex-outputpage"

// furnRecord is the decoration texts per 1-based page, as recorded (their spaces kept, for
// furnMarkKerned), in recorded order; nil when the document records none. A row whose
// compacted text is empty is left out.
type furnRecord map[int][]string

// documentDecorations is the document's decoration rows, wherever the front matter
// typing left them: the typed fields of a document built in this run, or the stored
// records a document read back from document.json keeps as they were.
func documentDecorations(document *paperdoc.Document) []frontpage.Decoration {
	switch {
	case document == nil:
		return nil
	case document.Frontmatter != nil:
		return document.Frontmatter.Decorations
	case document.PageDecorations != nil:
		return document.PageDecorations
	}
	return frontpage.PreviewDecorationRecords(frontpage.DecorationRecords(document.Extra))
}

// furnRecordOf groups the output routine's decoration rows by page.
func furnRecordOf(rows []frontpage.Decoration) furnRecord {
	var record furnRecord
	for _, row := range rows {
		if furnRecordRow(row) {
			if record == nil {
				record = furnRecord{}
			}
			record[int(row.Page)] = append(record[int(row.Page)], row.Text)
		}
	}
	return record
}

// mainMatterStart is the physical page where the main matter's folio 1 is printed,
// voted by the decorated pages whose first token is a bare folio number: the modal
// negative offset (number - page) over at least two pages (furnFolioOffset's majority),
// else page 1. Roman folios and "1.4." section numbers are no vote.
func mainMatterStart(record furnRecord) int {
	votes := map[int]int{}
	for page, texts := range record {
		if page < 1 {
			continue
		}
		for _, text := range texts {
			fields := strings.Fields(text)
			if len(fields) == 0 || !bareDigitRun(fields[0]) {
				continue
			}
			if value, err := strconv.Atoi(fields[0]); err == nil && value > 0 {
				votes[value-page]++
				break
			}
		}
	}
	best, offset, tied := 0, 0, false
	for candidate, count := range votes {
		if count > best {
			offset, best, tied = candidate, count, false
		} else if count == best {
			tied = true
		}
	}
	if tied || best < 2 || offset >= 0 {
		return 1
	}
	return 1 - offset
}

// furnStyles is the recorded runs of the rows furnRecordOf keeps, per page in the same
// order (furnsmallcaps.go reads their small-capitals runs).
type furnStyles map[int][]furnRowRuns

// furnStylesOf groups the kept rows' runs by page.
func furnStylesOf(rows []frontpage.Decoration) furnStyles {
	styles := furnStyles{}
	for _, row := range rows {
		if furnRecordRow(row) {
			styles[int(row.Page)] = append(styles[int(row.Page)], furnRowRunsOf(row))
		}
	}
	return styles
}

// furnRecordRow reports a row of the output routine's head or foot with printed text.
func furnRecordRow(row frontpage.Decoration) bool {
	return row.Source == furnOutputPageSource && !row.Invalid && furnCompact(row.Text) != ""
}

// furnCompact is a text as compared with a recorded row: NFKC, white space removed.
func furnCompact(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, norm.NFKC.String(text))
}

// furnEdges is one page's recorded furniture: its lines in y order, the number of recorded
// lines at its top (head) and at its bottom (foot).
type furnEdges struct {
	lines      [][]furnWord
	head, foot int
	rows       []string // the page's recorded rows
}

// furnRecorded is the recorded furniture of each layout page (index i is page i+1); nil
// when the document records none.
type furnRecorded []furnEdges

// furnRecordedPages reads every page's recorded edges once.
func furnRecordedPages(pages []LayoutPage, record furnRecord, styles furnStyles) furnRecorded {
	if record == nil {
		return nil
	}
	out := make(furnRecorded, len(pages))
	for index, page := range pages {
		number := pageNumberOf(page, index)
		out[index] = furnStyledEdges(page, record[number], styles[number])
		out[index].rows = record[number]
	}
	return out
}

// furnRecordedEdges matches the page's rows from its edges inward: head lines from the top
// down and foot lines from the bottom up, taken in turn by their rank from the edge (top
// first, then bottom, then the second from the top ...), each run stopping at its first
// line that is not a run of unused rows. No line between the two runs is furniture, and a
// line nearer its edge claims a row first, so a body line whose text equals a row (a "12"
// under the head or above the folio 12) stays body. On a page of recorded lines only the
// turn order splits nothing: furnSplit places those lines by the text block.
//
// The turn starts at the top, unless starting at the bottom matches more rows: a title
// frame whose title is the text of the foot's title row (slides/0025's "GMM, Indirect
// Inference and Bootstrap") took that row for its top line, and the recorded foot below
// could no longer be covered, so page 1 lost its foot.
func furnRecordedEdges(page LayoutPage, rows []string) furnEdges {
	return furnStyledEdges(page, rows, nil)
}

// furnStyledEdges is furnRecordedEdges with the rows' recorded runs (a row past the end of
// styles has none).
func furnStyledEdges(page LayoutPage, rows []string, styles []furnRowRuns) furnEdges {
	if len(rows) == 0 {
		return furnEdges{}
	}
	lines, _ := furnSortedLines(layoutLines(page))
	rows, styles = furnWrappedRows(lines, rows, styles)
	compact := make([]furnRow, len(rows))
	for index, row := range rows {
		runs := furnRowRuns{}
		if index < len(styles) {
			runs = styles[index]
		}
		compact[index] = furnRowOf(row, runs)
	}
	_, bottomRows := furnMatchEdges(lines, rows, compact, true)
	top, topRows := furnMatchEdges(lines, rows, compact, false)
	if bottomRows > topRows {
		// The top-first turn marked its own lines' kerned words last: match the winner again.
		bottom, _ := furnMatchEdges(lines, rows, compact, true)
		return bottom
	}
	return top
}

// furnMatchEdges is the page's edge runs taken in turn from the top (or, bottomFirst, from
// the bottom), and the number of rows they use.
func furnMatchEdges(lines [][]furnWord, rows []string, compact []furnRow, bottomFirst bool) (furnEdges, int) {
	used := make([]bool, len(rows))
	edges := furnEdges{lines: lines}
	open := [2]bool{true, true} // top, bottom
	side := 0
	if bottomFirst {
		side = 1
	}
	for (open[0] || open[1]) && edges.head+edges.foot < len(lines) {
		if open[side] {
			at := edges.head
			if side == 1 {
				at = len(lines) - 1 - edges.foot
			}
			line := lines[at]
			line, open[side] = furnLineRecorded(line, rows, compact, used)
			lines[at] = line
			if open[side] && side == 0 {
				edges.head++
			} else if open[side] {
				edges.foot++
			}
		}
		side = 1 - side
	}
	count := 0
	for _, taken := range used {
		if taken {
			count++
		}
	}
	return edges, count
}

// furnSplit is the page's head and foot lines. On a page of recorded lines only (no body
// between the runs) a line is head when its top stands above the derived text block's
// top edge, as furniture.go's margin gate reads it, and foot otherwise.
func (e furnEdges) furnSplit(blockTop float64) (head, foot [][]furnWord) {
	if e.head+e.foot < len(e.lines) || len(e.lines) == 0 {
		return e.lines[:e.head], e.lines[len(e.lines)-e.foot:]
	}
	split := 0
	for split < len(e.lines) && lineTop(e.lines[split]) < blockTop {
		split++
	}
	return e.lines[:split], e.lines[split:]
}

// furnLineRecorded reports whether the line's text is a run of the page's unused rows
// (compact: the rows compacted), marking them used, with the line's kerned words marked
// (furnMarkKerned) and its folio rows cut off the words beside them (furnCutFolioRows).
func furnLineRecorded(line []furnWord, rows []string, compact []furnRow, used []bool) ([]furnWord, bool) {
	text := furnLineText(line)
	chosen := []int{}
	if text.text == "" || !furnCover(text, 0, compact, 0, used, &chosen) {
		return line, false
	}
	line = furnCutFolioRows(line, compact, chosen)
	furnMarkKerned(line, rows, chosen)
	style := furnStyle{}
	for _, index := range chosen {
		if compact[index].style != (furnStyle{}) {
			style = compact[index].style
			style.single = style.single && len(chosen) == 1
			break
		}
	}
	if style != (furnStyle{}) {
		line[0].style = style
	}
	return line, true
}

// furnCover reports whether the line's text from byte at on is the concatenation of unused
// rows from index from on, in order (furnText.prefixAt: exact, or a small-capitals word as
// its row's word upper-cased), and marks those rows used, appending their indexes to chosen.
func furnCover(text furnText, at int, rows []furnRow, from int, used []bool, chosen *[]int) bool {
	if at == len(text.text) {
		return true
	}
	for index := from; index < len(rows); index++ {
		if used[index] || !text.prefixAt(at, rows[index]) {
			continue
		}
		used[index] = true
		*chosen = append(*chosen, index)
		if furnCover(text, at+len(rows[index].text), rows, index+1, used, chosen) {
			return true
		}
		used[index] = false
		*chosen = (*chosen)[:len(*chosen)-1]
	}
	return false
}

// furnBodyPages is the pages with their recorded head and foot words left out of the
// boxes the text block is measured on.
func furnBodyPages(pages []LayoutPage, recorded furnRecorded) []LayoutPage {
	if recorded == nil {
		return pages
	}
	out := make([]LayoutPage, len(pages))
	for index, page := range pages {
		out[index] = page
		edges := recorded[index]
		if edges.head+edges.foot == 0 {
			continue
		}
		out[index].Boxes = bodyBoxes(page, furnWordIndexes(edges))
	}
	return out
}

// furnWordIndexes is the page word indexes of a page's matched head and foot lines.
func furnWordIndexes(edges furnEdges) map[int]bool {
	furniture := map[int]bool{}
	for _, lines := range [][][]furnWord{edges.lines[:edges.head], edges.lines[len(edges.lines)-edges.foot:]} {
		for _, line := range lines {
			for _, word := range line {
				furniture[word.index] = true
			}
		}
	}
	return furniture
}

// bodyBoxes is the boxes of the page words outside furniture, as WirePage builds them.
func bodyBoxes(page LayoutPage, furniture map[int]bool) [][4]float64 {
	var boxes [][4]float64
	for at, word := range page.Words {
		if furniture[at] {
			continue
		}
		for _, box := range word.Boxes {
			if len(box) == 4 {
				boxes = append(boxes, [4]float64{box[0], box[1], box[2], box[3]})
			}
		}
	}
	return boxes
}
