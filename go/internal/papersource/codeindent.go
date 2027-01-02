package papersource

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
)

// The indentation of a listing's lines (decision 120). listings sets a line's leading spaces as lost space, a kern that
// is no text of the line; the glyph map records where TeX set the line's first glyph. A line set n columns right of the
// leftmost line of its listing starts with n spaces of real text (reading/rowlines.go). A printed line number stands
// before the code in its line: the code is measured behind it.

// flexibleColumns are the widths of a column in a listing that recorded none (columns=flexible, fullflexible), in ems of
// its type size: listings' basewidth of 0.45em, where the em of a typewriter face is its type size or 1.05 of it.
var flexibleColumns = []float64{0.45, 0.4725}

// codeLine is one line of a listing: where its code starts and the number printed beside it.
type codeLine struct {
	tabbingLine
	size   int64 // the type size of its first glyph
	number *lineNumber
	coded  bool // it holds code, not a number alone
	spaced bool // the reading has a space before its code
	// inset is how far the first glyph stands inside the columns of its token: fixed columns set each token in a box of
	// one column a letter, with equal gaps around and between the letters. A lone glyph stands in the middle of its column.
	inset int64
	lone  bool
}

// lineNumber is the number at the start of a listing's line.
type lineNumber struct {
	value, left, right int64
	start              reading.SlotKey
}

// codeOwner is a flow owner that is one line of a listing.
type codeOwner struct {
	listing int64
	group   int
	items   []*reading.FlowItem
	page    int // the page its line starts on
}

// bindCodeIndents records the columns each indented line of a listing starts with in the reading's input. The words printed
// behind the code are no part of a line.
func (s *Source) bindCodeIndents(input *reading.StreamInput, records []map[string]any, tree []printtree.Entity,
	behind map[reading.SlotKey]bool) error {
	if _, inventoried := s.manifest[s.streamPath+".glyphs.jsonl"]; !inventoried {
		return nil
	}
	owners := codeOwners(input.FlowCandidates, tree)
	if len(owners) == 0 {
		return nil
	}
	input.CodeIndents = map[reading.SlotKey]int64{}
	columns := newTextColumns(records, input.PageNumbers)
	widths := listingColumns(records)
	sets, pages := [][]*codeLine{}, []int64{}
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		for _, set := range codeRuns(codeLines(page, owners, behind)) {
			sets, pages = append(sets, set), append(pages, int64(page.Page))
		}
		return true, nil
	})
	if err != nil {
		return err
	}
	runs, lines := []*tabbingRun{}, map[*tabbingLine]*codeLine{}
	numbered := numberedListings(sets)
	for at, set := range sets {
		run := &tabbingRun{page: pages[at]}
		for _, line := range measuredCode(set, numbered[set[0].group], widths) {
			run.lines = append(run.lines, &line.tabbingLine)
			lines[&line.tabbingLine] = line
		}
		if len(run.lines) > 0 {
			columns.place(run)
			runs = append(runs, run)
		}
	}
	indentCode(joinRuns(runs), lines, widths, input.CodeIndents)
	return nil
}

// listingColumns is the width of a column of each listing that recorded one, by its entity.
func listingColumns(records []map[string]any) map[int64]int64 {
	widths := map[int64]int64{}
	for _, record := range records {
		if record["kind"] == "listing" && record["type"] == "columns" {
			entity, _ := record["entity"].(int64)
			widths[entity], _ = record["width_sp"].(int64)
		}
	}
	return widths
}

// codeOwners are the paragraphs of the document's listings, one for each line of code.
func codeOwners(candidates []*reading.FlowCandidate, tree []printtree.Entity) map[int64]*codeOwner {
	entities := make(map[int64]printtree.Entity, len(tree))
	for _, entity := range tree {
		entities[entity.ID] = entity
	}
	owners, groups := map[int64]*codeOwner{}, map[int64]int{}
	for _, candidate := range candidates {
		id, numbered := candidate.Owner.(int64)
		if !numbered || candidate.Role != "code" || candidate.Group != "paragraph" {
			continue
		}
		listing := enclosingListing(candidate.BoxEntity, entities)
		if listing == 0 {
			continue
		}
		if groups[listing] == 0 {
			groups[listing] = len(groups) + 1
		}
		owners[id] = &codeOwner{listing: listing, group: groups[listing], items: candidate.Items}
	}
	return owners
}

// enclosingListing is the listing a box stands in, 0 for none.
func enclosingListing(id int64, entities map[int64]printtree.Entity) int64 {
	for range len(entities) {
		entity, known := entities[id]
		if !known {
			return 0
		}
		if entity.Type == "listing" {
			return id
		}
		id = entity.Parent
	}
	return 0
}

// codeLines are the first printed line of each line of code on the page. A line that starts with digits apart from the
// rest is read as a numbered one; measuredCode takes the reading back where the digits are code.
func codeLines(page glyphMapPage, owners map[int64]*codeOwner, behind map[reading.SlotKey]bool) []*codeLine {
	g := page.Glyphs
	size := len(g.Text)
	if slices.ContainsFunc([]int{len(g.DX), len(g.DY), len(g.Owner), len(g.Slot), len(g.Flags), len(g.Font), len(g.Char)},
		func(column int) bool { return column != size }) {
		return nil
	}
	lines, byOwner := []*codeLine{}, map[int64]*codeLine{}
	x, y := int64(0), int64(0)
	for at := range size {
		x, y = x+g.DX[at], y+g.DY[at]
		id, slot := g.Owner[at], g.Slot[at]
		owner := owners[id]
		if _, moved := page.Matrices[strconv.Itoa(at+1)]; owner == nil || moved || behind[reading.SlotKey{Owner: id, Slot: slot}] || g.Flags[at]&unknownPosition != 0 || slot > int64(len(owner.items)) {
			continue
		}
		if owner.page = cmp.Or(owner.page, page.Page); owner.page != page.Page {
			continue // the rest of a line that starts on an earlier page
		}
		line := byOwner[id]
		if line == nil {
			line = &codeLine{tabbingLine: tabbingLine{group: owner.group, box: owner.listing, y: y}, lone: true}
			byOwner[id], lines = line, append(lines, line)
		}
		font := strconv.FormatInt(g.Font[at], 10)
		right := x
		if metric := page.Metrics[font+":"+strconv.FormatInt(g.Char[at], 10)]; len(metric) == 3 {
			right += metric[0]
		}
		line.read(owner.items, reading.SlotKey{Owner: id, Slot: slot}, [2]int64{x, right}, page.Fonts[font].Size)
	}
	return lines
}

// read adds the next glyph of the line, which stands between the two edges: a digit of its number, or the first glyph of
// its code, or the second, which tells the gaps between the letters of its token.
func (line *codeLine) read(items []*reading.FlowItem, at reading.SlotKey, edges [2]int64, size int64) {
	item := items[at.Slot-1]
	touching := line.number != nil && edges[0] >= line.number.left && 3*(edges[0]-line.number.right) < size
	switch {
	case line.coded:
		if at.Slot == line.start.Slot+1 && item.Space == "" && letterClass(item.Text) == letterClass(items[at.Slot-2].Text) {
			line.inset, line.lone = edges[0]-line.right, false
		}
	case len(item.Text) == 1 && unicode.IsDigit(rune(item.Text[0])) && (line.number == nil || touching):
		if line.number == nil {
			line.number, line.size = &lineNumber{left: edges[0], start: at}, size
		}
		line.number.value, line.number.right = 10*line.number.value+int64(item.Text[0]-'0'), edges[1]
	default:
		line.coded, line.spaced, line.size = true, item.Space != "", size
		line.start, line.left, line.right = at, edges[0], edges[1]
		if touching && !line.spaced {
			line.startsWithDigits()
		}
	}
}

// startsWithDigits takes the reading of the line's first digits as its number back: they are code.
func (line *codeLine) startsWithDigits() {
	line.coded, line.lone = true, false
	line.start, line.left, line.number = line.number.start, line.number.left, nil
}

// letterClass parts the letters of identifiers from other characters, which listings sets in tokens of their own.
func letterClass(text string) bool {
	return strings.IndexFunc(text, func(r rune) bool { return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) }) < 0
}

// codeRuns parts the page's lines into those of one listing that go down one column.
func codeRuns(lines []*codeLine) [][]*codeLine {
	runs := [][]*codeLine{}
	for at, line := range lines {
		if at == 0 || line.group != lines[at-1].group || line.y <= lines[at-1].y {
			runs = append(runs, nil)
		}
		runs[len(runs)-1] = append(runs[len(runs)-1], line)
	}
	return runs
}

// measuredCode are the run's lines that hold code, each starting where the column of its code does. Digits that are no line numbers
// are code, and the line starts with them.
func measuredCode(run []*codeLine, numbered bool, widths map[int64]int64) []*codeLine {
	measured := []*codeLine{}
	for _, line := range run {
		if line.number != nil && !numbered {
			line.startsWithDigits()
		}
		if width := widths[line.box]; width > 0 && line.lone {
			line.left -= (width - (line.right - line.left)) / 2
		} else if width > 0 {
			line.left -= line.inset
		}
		if line.coded {
			measured = append(measured, line)
		}
	}
	return measured
}

// numberedListings are the listings, by their group, whose lines start with their numbers on every page and in every column they go down.
// A table of counts that a page breaks has one line of them on one page (1 9148) and rows that read as numbered ones on the next
// (2 1862, 3 120; books/0013).
func numberedListings(runs [][]*codeLine) map[int]bool {
	numbered, whole, bare := map[int]bool{}, map[int]bool{}, map[int]bool{}
	for _, run := range runs {
		group, numbers, coded := run[0].group, 0, 0
		for _, line := range run {
			if line.number != nil {
				numbers++
			}
			if line.coded {
				coded++
			}
		}
		if numbers == 0 {
			bare[group] = bare[group] || coded > 0
			continue
		}
		before, known := numbered[group]
		numbered[group] = (before || !known) && numberedCode(run)
		whole[group] = whole[group] || numbers == len(run)
	}
	for group := range numbered {
		// Where every line has its number, lines without one tell that the digits are code.
		numbered[group] = numbered[group] && !(whole[group] && bare[group])
	}
	return numbered
}

// numberedCode tells whether the digits at the start of the run's lines are the numbers of a numbered listing: they grow
// down the page, end at one place, and stand beside the code of every line.
func numberedCode(run []*codeLine) bool {
	var last *lineNumber
	left, right, count := int64(math.MaxInt64), int64(math.MinInt64), 0
	for _, line := range run {
		number := line.number
		if number == nil {
			continue
		}
		if last != nil && (number.value <= last.value || apart(number.right, last.right) > levelTolerance) {
			return false
		}
		last, count = number, count+1
		left, right = min(left, number.left), max(right, number.right)
	}
	before, behind := true, true
	for _, line := range run {
		before = before && (!line.coded || line.left >= right)
		behind = behind && (!line.coded || line.left < left)
	}
	return count > 0 && (before || behind)
}

// codeColumn is the width of a column of the run's listing: the recorded one, else the flexible column that the line
// starts fit best.
func codeColumn(run *tabbingRun, lines map[*tabbingLine]*codeLine, recorded int64) float64 {
	if recorded > 0 {
		return float64(recorded)
	}
	size := float64(lines[run.lines[0]].size)
	left := run.left()
	misfit := func(em float64) float64 {
		sum := 0.0
		for _, line := range run.lines {
			steps := float64(line.left-left) / float64(em*size)
			sum += math.Abs(steps - math.Round(steps))
		}
		return sum
	}
	return float64(size * slices.MinFunc(flexibleColumns, func(a, b float64) int { return cmp.Compare(misfit(a), misfit(b)) }))
}

// indentCode sets the columns each line of code starts right of the leftmost of its run. Where lines are numbered, the
// code of all of them starts behind the listing's longest number, as on the page.
func indentCode(runs []*tabbingRun, lines map[*tabbingLine]*codeLine, widths map[int64]int64, indents map[reading.SlotKey]int64) {
	digits := map[int]int64{}
	for _, line := range lines {
		digits[line.group] = max(digits[line.group], line.number.digits())
	}
	for _, run := range runs {
		column := codeColumn(run, lines, widths[run.lines[0].box])
		if column <= 0 {
			continue
		}
		left := run.left()
		for _, line := range run.lines {
			steps := int64(math.Round(float64(line.left-left) / column))
			if width := digits[line.group]; width > 0 {
				number := lines[line].number
				steps += width - number.digits()
				if number == nil || !lines[line].spaced {
					steps++ // the space behind a number
				}
			}
			if steps > 0 {
				indents[line.start] = steps
			}
		}
	}
}

// digits is how many digits the number is printed with, 0 for no number.
func (number *lineNumber) digits() int64 {
	if number == nil {
		return 0
	}
	return int64(len(strconv.FormatInt(number.value, 10)))
}
