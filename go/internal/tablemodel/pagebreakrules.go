package tablemodel

import (
	"math"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/rubynum"
)

// The lines of a longtable at a page break. TeX records with each line the part of the table it was set in (its head, its foot;
// none for the body, decision 239). A line of a head or foot goes with the rows of that part: a flowing page, which leaves the
// copies at the page breaks out (WithoutPagination), leaves their lines out too and keeps every line of the body.

// printedPage is a page of a table with what a flowing page leaves out of it.
type printedPage struct {
	*NativeFragment
	roles  map[*NativeRow]string // of its rows
	copies map[*NativeRow]bool   // rows the flowing page leaves out
	again  map[*NativeRow]bool   // rows an earlier page printed
}

// flowing divides a printed page of a table into what a flowing page shows of it and its copies, each with its own lines.
func (p printedPage) flowing(first, last bool) (shown, left *NativeFragment) {
	shown, left = new(*p.NativeFragment), new(*p.NativeFragment)
	shown.Rows, left.Rows, shown.Rules, left.Rules = nil, nil, nil, nil
	var copies []*NativeRow
	parts := map[string]bool{}
	for _, native := range p.Rows {
		switch {
		case !p.copies[native]:
			shown.Rows = append(shown.Rows, native)
			continue
		case !p.again[native]: // a row that no page shows has its lines, for the outputs that repeat a head themselves
			left.Rows = append(left.Rows, native)
			parts[p.roles[native]] = true
		}
		copies = append(copies, native)
	}
	for _, rule := range p.Rules {
		switch {
		case !ofCopy(rule, copies, first, last):
			shown.Rules = append(shown.Rules, rule)
		case ofCopy(rule, left.Rows, first, last) && (parts[rule.Part] || rule.Part == ""):
			left.Rules = append(left.Rules, rule)
		}
	}
	return shown, left
}

// onceAtBreak leaves out the line a page begins the body with where the page before ends with the same one: an \hline that falls on
// a break is one line of the table, which TeX prints at the end of a page and again on the next.
func (p printedPage) onceAtBreak(before *NativeFragment, rules []*NativeRule) []*NativeRule {
	if before == nil {
		return rules
	}
	top := math.Inf(1)
	for _, row := range p.Rows {
		if !strings.HasPrefix(p.roles[row], "repeat") {
			top = min(top, rubynum.Float(row.OriginSP[len(row.OriginSP)-1]))
		}
	}
	under := rubynum.Float(bottomOf(lowest(before.Rows, math.Inf(1))))
	again := slices.IndexFunc(rules, func(rule *NativeRule) bool {
		return bodyLine(rule) && middleOf(rule) <= top && slices.ContainsFunc(before.Rules, func(end *NativeRule) bool {
			return bodyLine(end) && middleOf(end) >= under && rubynum.Float(end.RectSP[2]) == rubynum.Float(rule.RectSP[2]) &&
				rubynum.Float(end.RectSP[3]) == rubynum.Float(rule.RectSP[3])
		})
	})
	if again < 0 {
		return rules
	}
	return slices.Delete(slices.Clone(rules), again, again+1)
}

// bodyLine tells whether a rule is a horizontal line between rows of the body.
func bodyLine(rule *NativeRule) bool {
	return rule.Part == "" && !rule.InRow && len(rule.RectSP) == 4 && !rubynum.Less(rule.RectSP[2], rule.RectSP[3])
}

func middleOf(rule *NativeRule) float64 {
	return rubynum.Float(rubynum.Add(rule.RectSP[1], rubynum.Fdiv(rule.RectSP[3], 2.0)))
}

// namesAlone: a last page may print no row of the body, but the names of the columns that move behind the first head. Its other
// lines end the table and are moved behind the last row shown before; nil where the page is another one.
func (p printedPage) namesAlone(shown, before *NativeFragment) *NativeFragment {
	if before == nil || len(shown.Rows) == 0 || slices.ContainsFunc(shown.Rows, func(row *NativeRow) bool { return p.roles[row] != roleRepeatHead }) {
		return nil
	}
	var own, ending []*NativeRule
	for _, rule := range shown.Rules {
		if rule.InRow || rule.Part == roleRepeatHead {
			own = append(own, rule)
		} else {
			ending = append(ending, rule)
		}
	}
	moved := p.behind(ending, before)
	if moved != nil {
		shown.Rules = own
	}
	return moved
}

// behind moves the lines of a page without a row to show, as a last page that only ends the table, behind the last row shown
// before: as far below it as they stand below the copy over them. Nil without such lines.
func (p printedPage) behind(lines []*NativeRule, before *NativeFragment) *NativeFragment {
	last := lowest(before.Rows, math.Inf(1))
	moved := *before
	moved.Rows, moved.Rules = []*NativeRow{last}, nil
	for _, rule := range lines {
		if len(rule.RectSP) < 4 || rubynum.Less(rule.RectSP[2], rule.RectSP[3]) {
			continue
		}
		over, x, y := lowest(p.Rows, rubynum.Float(rule.RectSP[1])), any(int64(0)), rubynum.Sub(bottomOf(last), lines[0].RectSP[1])
		if over != nil {
			x, y = rubynum.Sub(last.OriginSP[0], over.OriginSP[0]), rubynum.Sub(bottomOf(last), bottomOf(over))
		}
		copied := *rule
		copied.RectSP = []any{rubynum.Add(rule.RectSP[0], x), rubynum.Add(rule.RectSP[1], y), rule.RectSP[2], rule.RectSP[3]}
		moved.Rules = append(moved.Rules, &copied)
	}
	if len(moved.Rules) == 0 {
		return nil
	}
	return &moved
}

func bottomOf(row *NativeRow) any {
	return rubynum.Add(rubynum.Add(row.OriginSP[len(row.OriginSP)-1], row.Height), row.Depth)
}

// lowest is the lowest of the rows that end at or above a height, nil when none does.
func lowest(rows []*NativeRow, height float64) *NativeRow {
	var found *NativeRow
	for _, row := range rows {
		if bottom := rubynum.Float(bottomOf(row)); bottom <= height && (found == nil || bottom > rubynum.Float(bottomOf(found))) {
			found = row
		}
	}
	return found
}

// ofCopy tells whether a line belongs to a page-break copy. first: the page shows the table's head; last: it shows its foot.
func ofCopy(rule *NativeRule, copies []*NativeRow, first, last bool) bool {
	switch {
	case rule.Part == roleRepeatHead:
		return !first
	case rule.Part == roleRepeatFoot:
		return !last
	case !rule.InRow || len(rule.RectSP) < 4:
		return false
	}
	center := middleOf(rule)
	return slices.ContainsFunc(copies, func(native *NativeRow) bool {
		top := rubynum.Float(native.OriginSP[len(native.OriginSP)-1])
		return top <= center && center <= rubynum.Float(bottomOf(native))
	})
}

// fragmentsFlowing are the table's printed pages, those of a longtable that breaks divided by flowing.
func (l *Layout) fragmentsFlowing() []*NativeFragment {
	printed := l.Model.printedParts()
	display, err := l.Model.DisplayRows()
	shown := WithoutPagination(display)
	if err != nil || len(printed) < 2 || !slices.ContainsFunc(printed, hasParts) && len(shown) == len(display) {
		return printed
	}
	kept := map[[2]int]bool{}
	for _, entry := range shown {
		kept[[2]int{entry.Row, entry.Occurrence}] = true
	}
	pages, first := l.printedPages(printed, display, kept)
	var pieces []*NativeFragment
	var before *NativeFragment
	for index, page := range pages {
		shown, left := page.flowing(index == first, index == len(pages)-1)
		shown.Rules = page.onceAtBreak(before, shown.Rules)
		ending := page.namesAlone(shown, before)
		switch {
		case ending != nil:
			left = ending
		case len(shown.Rows) > 0:
			before = shown
		case len(shown.Rules) > 0 && before != nil:
			shown = page.behind(shown.Rules, before)
		default:
			shown = nil
		}
		for _, piece := range []*NativeFragment{shown, left} {
			if piece != nil && len(piece.Rows) > 0 {
				pieces = append(pieces, piece)
			}
		}
	}
	return pieces
}

// printedPages are the pages with their copies, and which of them shows the repeated head: the first, unless it has a head of
// its own, then the one whose names of columns are shown, -1 when none is.
func (l *Layout) printedPages(printed []*NativeFragment, display []DisplayRow, kept map[[2]int]bool) ([]printedPage, int) {
	pages, first, index := []printedPage{}, -1, 0
	if !HeadOfLaterPages(display) || slices.ContainsFunc(printed[0].Rules, func(rule *NativeRule) bool { return rule.Part == roleRepeatHead }) {
		first = 0
	}
	for number, fragment := range printed {
		page := printedPage{fragment, map[*NativeRow]string{}, map[*NativeRow]bool{}, map[*NativeRow]bool{}}
		for _, native := range fragment.Rows {
			entry := display[index]
			index++
			page.roles[native], page.again[native] = entry.Role, entry.Occurrence > 0
			page.copies[native] = !kept[[2]int{entry.Row, entry.Occurrence}]
			if entry.Role == roleRepeatFoot { // shown as the last page prints it
				page.copies[native] = number < len(printed)-1
			}
			if first < 0 && entry.Role == roleRepeatHead && !page.copies[native] {
				first = number
			}
		}
		pages = append(pages, page)
	}
	return pages, first
}

func hasParts(fragment *NativeFragment) bool {
	return slices.ContainsFunc(fragment.Rules, func(rule *NativeRule) bool { return rule.Part != "" })
}
