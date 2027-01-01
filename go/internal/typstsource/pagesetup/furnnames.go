package pagesetup

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// headMark is one of LaTeX's marks as a head prints it: the marks of the headings down to the level depth, the first
// on the page (\rightmark) or the last (\leftmark).
type headMark struct {
	depth int
	first bool
}

// furnState is what a heading does to a mark. A numbered heading of the mark's own level names it. The others are read
// from the record: LaTeX's \chapter clears the section's mark, \section* leaves it, and a contents list names both.
type furnState int

const (
	furnUnsettled furnState = iota
	furnNames               // its title as it is
	furnCapitals            // its title in capitals
	furnClears              // the mark is empty
	furnPasses              // the mark before it stays
)

// furnEffect is what a heading does to a mark, and the text before its title where that is its own.
type furnEffect struct {
	state furnState
	own   string
}

// furnHeadingMark is a heading at the mark of one depth.
type furnHeadingMark struct {
	depth int
	id    string
}

// furnNaming is what the heads of a document name: its headings, the form of their names, and what each heading does.
type furnNaming struct {
	headings []furnHeading
	forms    map[furnFormKey]furnForm
	settled  map[furnHeadingMark]furnEffect
	classes  map[string][]headMark // the marks a page class prints, in the order of the line
	opens    map[int]bool          // the pages where a chapter opens and LaTeX printed no head
	allOpen  bool                  // every heading of the highest level opens such a page
	// owned: a heading may have a name of another form than the others of its level, when its title ends it and every
	// page that names the heading prints it (books/0007: "Appendix. A. Formal type theory", "Chapter 2 Notes").
	owned bool
}

// furnReading is one way to read what a mark is on a page: the heading it names ("" for none) and what the headings
// not settled before do to it.
type furnReading struct {
	name    HeadName
	heading string
	settles map[furnHeadingMark]furnEffect
}

// furnNamingOf reads which marks the pages print; nil when the record names no two headings, or when one page prints
// another text than the marks would: then no name is printed.
func furnNamingOf(headings []furnHeading, record furnRecord, labels map[int64]string) *furnNaming {
	pages := furnNamedPages(record, labels)
	if len(headings) < 2 || len(pages) == 0 {
		return nil
	}
	opens, all := furnOpeningPages(headings, pages)
	base := furnNaming{headings: headings, forms: furnForms(pages, headings), opens: opens, allOpen: all}
	pages = slices.DeleteFunc(pages, func(page furnNamedPage) bool { return base.opens[page.number] })
	found := base.classMarks(pages)
	if found == nil || len(found.classes["odd"]) == 0 || len(found.classes["even"]) == 0 {
		base.owned = true
		if owned := base.classMarks(pages); owned != nil && (found == nil || len(owned.classes["odd"]) > 0 && len(owned.classes["even"]) > 0) {
			return owned
		}
	}
	return found
}

// classMarks is the naming with the marks of each page class; nil when the pages name fewer than two headings.
func (n *furnNaming) classMarks(pages []furnNamedPage) *furnNaming {
	parity := func(rest int) []furnNamedPage {
		return slices.DeleteFunc(slices.Clone(pages), func(page furnNamedPage) bool { return page.number%2 != rest })
	}
	if marks, both, ok := n.marksOf(pages, nil); ok && len(both) > 1 {
		return n.settle(map[string][]headMark{"odd": marks, "even": marks}, pages)
	}
	even, evenNames, _ := n.marksOf(parity(0), nil)
	odd, oddNames, _ := n.marksOf(parity(1), even)
	maps.Copy(evenNames, oddNames)
	if len(evenNames) < 2 {
		return nil
	}
	return n.settle(map[string][]headMark{"odd": odd, "even": even}, pages)
}

// furnOpeningPages is the pages after the first that a heading of the highest level stands on and LaTeX printed no name
// on: a chapter opens there, in the page style plain. all: every page with such a heading is one.
func furnOpeningPages(headings []furnHeading, pages []furnNamedPage) (opens map[int]bool, all bool) {
	top := furnTopLevel(headings)
	opens, all = map[int]bool{}, true
	for _, heading := range headings {
		if heading.level == top && heading.page > 1 {
			opens[heading.page] = true
		}
	}
	for _, page := range pages {
		if opens[page.number] && !slices.Contains(page.heads, "") {
			delete(opens, page.number)
			all = false
		}
	}
	return opens, all
}

// furnTopLevel is the headings' highest level.
func furnTopLevel(headings []furnHeading) int {
	top := headings[0].level
	for _, heading := range headings {
		top = min(top, heading.level)
	}
	return top
}

// marksOf is the marks that the pages' heads are, one or two, with the headings they name: the fewest and shallowest
// that every page bears out. Where the first and the last mark of a page read alike the choice is LaTeX's custom: a
// deeper mark than the other pages' (above) is the first on its page, a shallower one the last.
func (n *furnNaming) marksOf(pages []furnNamedPage, other []headMark) ([]headMark, map[string]bool, bool) {
	depths := []int{}
	for _, heading := range n.headings {
		if !slices.Contains(depths, heading.level) {
			depths = append(depths, heading.level)
		}
	}
	slices.Sort(depths)
	last := []bool{false, true}
	for _, depth := range depths {
		if len(other) > 0 && depth > other[0].depth {
			last = []bool{true, false}
		}
		for _, first := range last {
			if marks := []headMark{{depth, first}}; n.bornOut(pages, marks) {
				return marks, n.reading(pages, marks).named, true
			}
		}
	}
	for _, marks := range furnPairs(depths) {
		if n.bornOut(pages, marks) {
			return marks, n.reading(pages, marks).named, true
		}
	}
	return nil, map[string]bool{}, false
}

// furnPairs is the pairs of marks that a head may print, the shallower one the last on its page and the deeper one the
// first, in either order.
func furnPairs(depths []int) [][]headMark {
	pairs := [][]headMark{}
	for index, outer := range depths {
		for _, inner := range depths[index+1:] {
			pairs = append(pairs, []headMark{{outer, false}, {inner, true}}, []headMark{{inner, true}, {outer, false}})
		}
	}
	return pairs
}

// bornOut reports marks that every page bears out and that name a heading.
func (n *furnNaming) bornOut(pages []furnNamedPage, marks []headMark) bool {
	read := n.reading(pages, marks)
	return read != nil && len(read.named) > 0
}

// settle is the naming with the classes' marks, and what each heading does to them.
func (n *furnNaming) settle(classes map[string][]headMark, pages []furnNamedPage) *furnNaming {
	read := *n
	read.classes, read.settled = classes, map[furnHeadingMark]furnEffect{}
	for _, class := range slices.Sorted(maps.Keys(classes)) {
		marks := classes[class]
		own := slices.DeleteFunc(slices.Clone(pages), func(page furnNamedPage) bool { return furnClassOf(page.number-1) != class })
		if len(marks) == 0 {
			continue
		}
		if known := n.reading(own, marks); known != nil {
			maps.Copy(read.settled, known.settled)
		}
	}
	if !n.allOpen {
		read.opens = maps.Clone(n.opens)
		maps.DeleteFunc(read.opens, func(page int, _ bool) bool { return !read.names(page) })
	}
	return &read
}

// names reports a page on which a head would print a name by the marks of its class.
func (n *furnNaming) names(page int) bool {
	return slices.ContainsFunc(n.classes[furnClassOf(page-1)], func(mark headMark) bool {
		heading, ok := n.current(n.settled, mark, page)
		return ok && n.nameAt(heading, mark.depth) != nil
	})
}

// furnRead is the pages read so far: what the headings do, the headings named, and the text beside the names, one for
// all pages.
type furnRead struct {
	settled map[furnHeadingMark]furnEffect
	named   map[string]bool
	beside  *string
}

// reading reads the pages with these marks; nil when a page prints anything else.
func (n *furnNaming) reading(pages []furnNamedPage, marks []headMark) *furnRead {
	read := &furnRead{settled: map[furnHeadingMark]furnEffect{}, named: map[string]bool{}}
	for _, page := range pages {
		if !slices.ContainsFunc(page.heads, func(head string) bool { return n.readPage(read, page.number, head, marks) }) {
			return nil
		}
	}
	return read
}

// readPage takes the first way to read the page's head that fits the pages before it.
func (n *furnNaming) readPage(read *furnRead, page int, head string, marks []headMark) bool {
	seconds := []furnReading{{}}
	if len(marks) > 1 {
		seconds = n.readings(read.settled, marks[1], page, "")
	}
	whole := ""
	if n.owned && len(marks) == 1 {
		whole = head
	}
	for _, first := range n.readings(read.settled, marks[0], page, whole) {
		for _, second := range seconds {
			beside, ok := furnBeside(head, first.name, second.name, len(marks) > 1)
			if !ok || (read.beside != nil && *read.beside != beside) {
				continue
			}
			read.beside = &beside
			for _, taken := range []furnReading{first, second} {
				maps.Copy(read.settled, taken.settles)
				if taken.heading != "" {
					read.named[taken.heading] = true
				}
			}
			return true
		}
	}
	return false
}

// furnBeside is what the head prints beside its names, as compared; false when it does not print them.
func furnBeside(head string, first, second HeadName, pair bool) (string, bool) {
	for _, name := range []HeadName{first, second} {
		if name.Plain && !strings.Contains(furnCompact(head), furnCompact(name.Text())) {
			return "", false
		}
	}
	forms := []string{"^" + first.pattern() + "(.*)" + second.pattern() + "$"}
	if !pair {
		forms = append(forms, "^(.*)"+first.pattern()+"$")
	}
	for _, form := range forms {
		if match := regexp.MustCompile(form).FindStringSubmatch(furnFold(head)); match != nil {
			return match[1], true
		}
	}
	return "", false
}

// furnFold is a text's letters and digits in lower case.
func furnFold(text string) string {
	return strings.ToLower(strings.Map(func(r rune) rune {
		if furnLetterOrDigit(r) {
			return r
		}
		return -1
	}, furnCompact(text)))
}

// furnLetterOrDigit reports a letter or a digit.
func furnLetterOrDigit(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// readings is the ways to read the mark on the page, the likeliest first. whole is the page's head where a heading may
// have a name of its own, else "".
func (n *furnNaming) readings(settled map[furnHeadingMark]furnEffect, mark headMark, page int, whole string) []furnReading {
	heading, ok := n.current(settled, mark, page)
	if !ok {
		return []furnReading{{}}
	}
	at := furnHeadingMark{mark.depth, heading.id}
	take := func(effect furnEffect) furnReading {
		name, _ := heading.name(n.forms, effect)
		return furnReading{name: name, heading: heading.id, settles: map[furnHeadingMark]furnEffect{at: effect}}
	}
	if effect, known := settled[at]; known {
		if effect.state == furnClears {
			return []furnReading{{}}
		}
		return []furnReading{take(effect)}
	}
	out := []furnReading{}
	if _, formed := n.forms[heading.formKey()]; formed || heading.number == "" {
		out = append(out, take(furnEffect{state: furnNames}), take(furnEffect{state: furnCapitals}))
	}
	if own, ok := heading.ownName(whole); ok {
		out = append(out, take(own))
	}
	if heading.number != "" && heading.level == mark.depth {
		return out
	}
	return append(out, n.unnamed(settled, mark, page, at)...)
}

// unnamed is the readings of a mark that the page's heading does not name: the mark before it stays, or it is cleared.
func (n *furnNaming) unnamed(settled map[furnHeadingMark]furnEffect, mark headMark, page int, at furnHeadingMark) []furnReading {
	out := []furnReading{}
	passed := maps.Clone(settled)
	passed[at] = furnEffect{state: furnPasses}
	for _, before := range n.readings(passed, mark, page, "") {
		if before.heading != "" {
			settles := maps.Clone(before.settles)
			settles[at] = furnEffect{state: furnPasses}
			out = append(out, furnReading{name: before.name, heading: before.heading, settles: settles})
		}
	}
	return append(out, furnReading{settles: map[furnHeadingMark]furnEffect{at: {state: furnClears}}})
}

// current is the heading whose mark the page has: the first on the page or the last, else the last before it.
func (n *furnNaming) current(settled map[furnHeadingMark]furnEffect, mark headMark, page int) (furnHeading, bool) {
	found, ok := furnHeading{}, false
	for _, heading := range n.headings {
		if heading.level > mark.depth || heading.page > page || settled[furnHeadingMark{mark.depth, heading.id}].state == furnPasses {
			continue
		}
		if ok && mark.first && found.page == page {
			break
		}
		found, ok = heading, true
	}
	return found, ok
}
