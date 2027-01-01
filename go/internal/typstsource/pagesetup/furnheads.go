package pagesetup

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// The names in the page heads as Typst: each heading that sets a mark is followed by #ltd-mark, with its name for the
// left and the right mark, and the header reads the mark of its page with #ltd-head (headDefinitions).

const (
	// furnLeftName and furnRightName stand in a segment for the name that the shallower and the deeper mark hold.
	furnLeftName  = '\uE005'
	furnRightName = '\uE006'
	// furnOpens is the band that marks a sampled page on which a chapter opens (furnNaming.opens).
	furnOpens = "opens"
	// furnNameless is the band that marks one whose head is no example of its class, which prints names: it lacks a name
	// (past a chapter's opening, before its first section), or names a title with a formula, whose end cannot be told from
	// the words after it. The class is read from its other pages.
	furnNameless = "nameless"
	// furnNameSlack is how much wider than the recorded name of the sampled page, by its letters, a name may be set.
	furnNameSlack = 1.1
)

// MarkDefinition is the function by which a heading sets its names, in main.typ and in the chapter files that use it.
const MarkDefinition = `// The names in the page heads, as LaTeX's marks: a heading sets the left name, the right one or both, none to clear it.
#let ltd-mark(opens: false, ..names) = [#metadata((opens: opens, names: names.named())) <ltd-mark>]`

// headDefinitions are the functions by which the header of main.typ reads the names.
const headDefinitions = MarkDefinition + `
// Whether a chapter opens on this page, whose head is then without a name.
#let ltd-opens() = query(<ltd-mark>).any(m => m.value.opens and m.location().page() == here().page())
// The name on this page: of the first or the last mark that stands on it, else of the last one before it.
#let ltd-head(side, first: false) = context if not ltd-opens() {
  let marks = query(<ltd-mark>).filter(m => side in m.value.names and m.location().page() <= here().page())
  let own = marks.filter(m => m.location().page() == here().page())
  if marks.len() > 0 { (if first and own.len() > 0 { own.first() } else { marks.last() }).value.names.at(side) }
}`

// HeadNames is the names that the page heads print and the headings that set them.
type HeadNames struct {
	marks          map[string]HeadMark
	written        map[string]bool
	dropped        bool
	header, footer string
	left           *HeadsLeftOut // what the record prints beside the names and this header and footer do not
}

// HeadMark is what one heading's mark holds.
type HeadMark struct {
	Sides []HeadSide
	Opens bool // LaTeX printed no head on the page the heading opens
}

// HeadSide is one side of a mark; a nil Name clears it.
type HeadSide struct {
	Side string
	Name *HeadName
}

// Take is the mark the heading sets, and notes that it is written; false for a heading that sets none.
func (h *HeadNames) Take(id string) (HeadMark, bool) {
	if h == nil || h.dropped {
		return HeadMark{}, false
	}
	mark, ok := h.marks[id]
	if ok {
		h.written[id] = true
	}
	return mark, ok
}

// Live reports that the heads print names. They do when every mark was written: past a heading that was set in another
// way (inside the front matter, by the bibliography) the head would go on with the name before it, so then none prints.
func (h *HeadNames) Live() bool {
	if h == nil || h.dropped {
		return false
	}
	h.dropped = len(h.written) < len(h.marks)
	return !h.dropped
}

// definitions is the functions that main.typ needs: those of the header, else the one by which the marks already written
// stay without effect.
func (h *HeadNames) definitions() string {
	switch {
	case h.Live():
		return headDefinitions
	case h != nil && len(h.written) > 0:
		return MarkDefinition
	}
	return ""
}

// sides names the two marks: the depth of the shallower is left, a deeper one right.
func (n *furnNaming) sides() map[int]string {
	depths := map[int]bool{}
	for _, marks := range n.classes {
		for _, mark := range marks {
			depths[mark.depth] = true
		}
	}
	sides := map[int]string{}
	for index, depth := range slices.Sorted(maps.Keys(depths)) {
		sides[depth] = []string{"left", "right"}[min(index, 1)]
	}
	return sides
}

// sample is the layout pages from the first on until three pages of each class that prints names were seen: a book's
// first pages open chapters.
func (n *furnNaming) sample(data LayoutData) []LayoutPage {
	missing := map[string]int{"odd": 3, "even": 3}
	pages := []LayoutPage{}
	data.eachPage(1, furnSampleLimit, func(page LayoutPage) bool {
		pages = append(pages, page)
		if class := furnClassOf(page.Number - 1); !n.opens[page.Number] && n.legible(page.Number) {
			missing[class]--
		}
		return len(pages) >= 3 && missing["odd"] <= 0 && missing["even"] <= 0
	})
	return pages
}

// legible reports a page whose head prints every name of its class, each of them text alone.
func (n *furnNaming) legible(page int) bool {
	marks := n.classes[furnClassOf(page-1)]
	return len(marks) > 0 && !slices.ContainsFunc(marks, func(mark headMark) bool {
		heading, ok := n.current(n.settled, mark, page)
		return !ok || !heading.plain || n.nameAt(heading, mark.depth) == nil
	})
}

// markLines puts the names' stand-ins in the sampled pages' head and foot lines, and marks the pages where a chapter opens.
func (n *furnNaming) markLines(sampled []LayoutPage, perPage []map[string][]furnLine, rows []frontpage.Decoration) {
	if n == nil {
		return
	}
	sides := n.sides()
	for index, page := range sampled {
		number := pageNumberOf(page, index)
		if index == 0 || perPage[index] == nil {
			continue
		}
		if n.opens[number] {
			perPage[index][furnOpens] = []furnLine{}
			continue
		}
		marks := n.classes[furnClassOf(number-1)]
		if len(marks) > 0 && !n.legible(number) {
			perPage[index][furnNameless] = []furnLine{}
			continue
		}
		for _, mark := range marks {
			heading, ok := n.current(n.settled, mark, number)
			if !ok {
				continue
			}
			if name := n.nameAt(heading, mark.depth); name != nil {
				shape, size := furnNameStyle(rows, number, *name)
				spot := furnNameSpot{key: regexp.MustCompile("^" + name.pattern() + "$"), side: sides[mark.depth], size: size,
					call: furnNameCall(sides[mark.depth], mark.first, shape), widest: n.widest(mark.depth)}
				spot.markIn(perPage[index])
			}
		}
	}
}

// nameAt is what the heading's mark of a depth holds, nil for a cleared one. What the record does not say of an
// unnumbered heading of the mark's own level is taken from the others of its kind when two or more all name themselves;
// else its mark is empty.
func (n *furnNaming) nameAt(heading furnHeading, depth int) *HeadName {
	effect := n.settled[furnHeadingMark{depth, heading.id}]
	if effect.state == furnUnsettled && heading.level == depth {
		effect.state = n.custom(depth, heading.number != "")
	}
	if effect.state != furnNames && effect.state != furnCapitals {
		return nil
	}
	name, ok := heading.name(n.forms, effect)
	if !ok {
		return nil
	}
	return &name
}

// custom is what the headings of the level do to their own mark.
func (n *furnNaming) custom(level int, numbered bool) furnState {
	if numbered {
		return furnNames
	}
	found, count := furnClears, 0
	for _, heading := range n.headings {
		effect := n.settled[furnHeadingMark{level, heading.id}]
		state := effect.state
		if heading.level != level || heading.number != "" || state == furnUnsettled {
			continue
		}
		if effect.own != "" || (state != furnNames && state != furnCapitals) || (count > 0 && state != found) {
			return furnClears
		}
		found, count = state, count+1
	}
	if count < 2 {
		return furnClears
	}
	return found
}

// widest is the number of letters of the longest name a mark holds.
func (n *furnNaming) widest(depth int) int {
	most := 0
	for _, heading := range n.headings {
		if heading.level > depth {
			continue
		}
		if name := n.nameAt(heading, depth); name != nil {
			most = max(most, utf8.RuneCountInString(name.Text()))
		}
	}
	return most
}

// furnNameSpot is a name as a page's head prints it: the form of its text, its recorded size in points (0 for none), the
// mark it is of and its Typst.
type furnNameSpot struct {
	key        *regexp.Regexp
	size       float64
	side, call string
	widest     int
}

// markIn replaces the words that are the name in the page's lines, wherever they stand.
func (s furnNameSpot) markIn(bands map[string][]furnLine) {
	for _, lines := range bands {
		for at := range lines {
			if !s.markLine(lines[at]) {
				continue
			}
			// The words' own sizes are no measure of small capitals, which a font may set as smaller capitals (books/0007).
			if s.size > 0 {
				lines[at].size = s.size
			}
			return
		}
	}
}

// markLine replaces the name in the line's segments; false when none holds it.
func (s furnNameSpot) markLine(line furnLine) bool {
	for index := range line.segments {
		if s.mark(&line.segments[index]) {
			return true
		}
	}
	return false
}

// mark replaces the run of the segment's words that is the name with its stand-in; false when there is none.
func (s furnNameSpot) mark(segment *furnSegment) bool {
	words := make([]string, len(segment.words))
	for index, word := range segment.words {
		words[index] = furnFold(word)
	}
	for from := range words {
		for to := from + 1; to <= len(words); to++ {
			if !s.key.MatchString(strings.Join(words[from:to], "")) {
				continue
			}
			stand := furnStand(s.side)
			letters := utf8.RuneCountInString(strings.Join(segment.words[from:to], " "))
			segment.grown = furnNameSlack * (segment.x1 - segment.x0) * max(1, float64(s.widest)/float64(max(letters, 1)))
			segment.words = slices.Concat(segment.words[:from:from], []string{stand}, segment.words[to:])
			if segment.kerned != nil {
				segment.kerned = slices.Concat(segment.kerned[:from:from], []bool{false}, segment.kerned[to:])
			}
			segment.calls = append(slices.Clone(segment.calls), stand, s.call)
			return true
		}
	}
	return false
}

// furnStand is the word that stands for the name of a side.
func furnStand(side string) string {
	if side == "right" {
		return string(furnRightName)
	}
	return string(furnLeftName)
}

// furnNameCall is the name of the page's mark in Typst, in the shape LaTeX set it.
func furnNameCall(side string, first bool, shape string) string {
	call := "#ltd-head(" + text.TypstString(side)
	if first {
		call += ", first: true"
	}
	call += ")"
	switch {
	case strings.HasPrefix(shape, "sc"):
		return "#smallcaps[" + call + "]"
	case strings.HasPrefix(shape, "it"), strings.HasPrefix(shape, "sl"):
		return "#emph[" + call + "]"
	}
	return call
}

// furnNameStyle is the font shape and the size in points of the recorded run that prints most of the name.
func furnNameStyle(rows []frontpage.Decoration, page int, name HeadName) (shape string, size float64) {
	longest := 0
	for _, row := range rows {
		if int(row.Page) != page || !furnRecordRow(row) {
			continue
		}
		for _, run := range row.Runs {
			if part := furnFold(run.Text); run.Style != nil && len(part) > longest && strings.Contains(furnFold(name.Text()), part) {
				shape, size, longest = run.Style.Shape, geometry.SPToBP(float64(run.Style.SizeSP)), len(part)
			}
		}
	}
	return shape, size
}

// marksOfHeadings is the mark each heading sets on the sides that the heads print. A mark that clears a side before
// anything named it is left out.
func (n *furnNaming) marksOfHeadings(printed func(side string) bool) map[string]HeadMark {
	marks, top := map[string]HeadMark{}, furnTopLevel(n.headings)
	for _, heading := range n.headings {
		if n.opens[heading.page] && heading.level == top {
			marks[heading.id] = HeadMark{Opens: true}
		}
	}
	sides := n.sides()
	for _, depth := range slices.Sorted(maps.Keys(sides)) {
		if !printed(sides[depth]) {
			continue
		}
		named := false
		for _, heading := range n.headings {
			if heading.level > depth || n.settled[furnHeadingMark{depth, heading.id}].state == furnPasses {
				continue
			}
			name := n.nameAt(heading, depth)
			if name == nil && !named {
				continue
			}
			named = true
			mark := marks[heading.id]
			mark.Sides = append(mark.Sides, HeadSide{Side: sides[depth], Name: name})
			marks[heading.id] = mark
		}
	}
	return marks
}

// furnPrintsName reports a header or footer that prints the name of the side.
func furnPrintsName(lines, side string) bool {
	return strings.Contains(lines, "#ltd-head("+text.TypstString(side))
}

// heads is the names that the pattern's lines print, with their header and footer; nil when no line prints one.
func (n *furnNaming) heads(pattern furnPattern) *HeadNames {
	header, footer := pattern.bandExpr("head"), pattern.bandExpr("foot")
	printed := func(side string) bool { return furnPrintsName(header+footer, side) }
	if !printed("left") && !printed("right") {
		return nil
	}
	return &HeadNames{marks: n.marksOfHeadings(printed), written: map[string]bool{}, header: header, footer: footer}
}
