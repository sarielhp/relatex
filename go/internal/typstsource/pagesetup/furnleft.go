package pagesetup

import (
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Heads and feet left out: a line whose text changes over the document and is not the name of the page's heading prints
// nowhere in Typst, and the export says so (typst.heads_left_out). Every recorded page after the first is compared with
// what its class prints. Page 1 is not read: its head is the front matter's.

// HeadsLeftOut is what LaTeX's heads and feet print and Typst's do not.
type HeadsLeftOut struct {
	Pages []int  // LaTeX's pages with a text that Typst leaves out
	Text  string // the text left out on the first of them
	// Unnamed is the headings after which Typst's heads have no name, though others of their kind are named: no page of
	// LaTeX's shows how theirs is written.
	Unnamed []string
}

// String is the diagnostic's text.
func (h *HeadsLeftOut) String() string {
	parts := []string{}
	if len(h.Pages) > 0 {
		pages := "page "
		if len(h.Pages) > 1 {
			pages = "pages "
		}
		parts = append(parts, "Typst leaves out text of LaTeX's heads or feet on the PDF's "+pages+furnRanges(h.Pages)+" (on page "+
			strconv.Itoa(h.Pages[0])+" \""+h.Text+"\"): it is not the same on all pages and not found to be the name of each page's chapter or section")
	}
	if len(h.Unnamed) > 0 {
		parts = append(parts, "Typst's heads have no name after "+strings.Join(h.Unnamed, ", ")+": LaTeX's heads never show one for them")
	}
	return strings.Join(parts, ". ")
}

// furnRanges is ascending pages as "4, 6-10".
func furnRanges(pages []int) string {
	parts := []string{}
	for from := 0; from < len(pages); {
		to := from
		for to+1 < len(pages) && pages[to+1] == pages[to]+1 {
			to++
		}
		part := strconv.Itoa(pages[from])
		if to > from {
			part += "-" + strconv.Itoa(pages[to])
		}
		parts, from = append(parts, part), to+1
	}
	return strings.Join(parts, ", ")
}

// LeftOut is the heads and feet that the written page lines do not print, nil when they print all.
func (s PageSetup) LeftOut() *HeadsLeftOut {
	if s.Heads.Live() {
		return s.Heads.left
	}
	return s.headsLeft
}

// leftOut compares the record's pages with what the pattern prints on them; names is nil when the pattern has none.
func (p furnPattern) leftOut(record furnRecord, labels map[int64]string, names *furnNaming) *HeadsLeftOut {
	left := &HeadsLeftOut{Unnamed: names.unnamedHeadings(p)}
	for _, page := range furnSortedPages(record) {
		if page == 1 {
			continue
		}
		folio, _ := normalizedPageLabel(labels, page-1)
		words, headings := p.printedOn(page, names)
		for _, row := range record[page] {
			text := furnSpaced(row)
			if text == folio || strings.Contains(words, furnLettersBeside(text, headings)) {
				continue
			}
			if len(left.Pages) == 0 {
				left.Text = text
			}
			left.Pages = append(left.Pages, page)
			break
		}
	}
	if len(left.Pages) == 0 && len(left.Unnamed) == 0 {
		return nil
	}
	return left
}

// furnSortedPages is the recorded pages in order.
func furnSortedPages(record furnRecord) []int {
	pages := []int{}
	for page := range record {
		pages = append(pages, page)
	}
	slices.Sort(pages)
	return pages
}

// furnLettersBeside is a text's letters in lower case without the names in it. Numbers are not compared: a folio's and a
// total's change with the pages, and a line prints as fixed text only where most pages print it whole (heldToRecord).
func furnLettersBeside(text string, names []*regexp.Regexp) string {
	text = furnFold(text)
	for _, name := range names {
		if at := name.FindStringIndex(text); at != nil {
			text = text[:at[0]] + text[at[1]:]
		}
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) {
			return r
		}
		return -1
	}, text)
}

// furnLogoText is the logos in a line's words as the record spells them.
var furnLogoText = strings.NewReplacer(string(furnLatexMark), "LaTeX", string(furnTexMark), "TeX")

// printedOn is what the page's head and foot print: the letters of their fixed words, and the names of headings as
// LaTeX's heads have them.
func (p furnPattern) printedOn(page int, names *furnNaming) (letters string, headings []*regexp.Regexp) {
	class := furnClassOf(page - 1)
	bands := p.byClass[class]
	if opening, ok := p.byClass[furnOpens]; ok && names != nil && names.opens[page] {
		bands = opening
	}
	words := []string{}
	for _, band := range []string{"head", "foot"} {
		for _, line := range bands[band] {
			for _, segment := range line.segments {
				words = append(append(words, segment.lead), segment.words...)
			}
		}
	}
	if names != nil {
		headings = names.namesOn(page, words)
	}
	return furnLettersBeside(furnLogoText.Replace(strings.Join(words, "")), nil), headings
}

// namesOn is the names whose stand-ins are among the words, as patterns of the page's own names.
func (n *furnNaming) namesOn(page int, words []string) []*regexp.Regexp {
	names, sides := []*regexp.Regexp{}, n.sides()
	for _, mark := range n.classes[furnClassOf(page-1)] {
		heading, ok := n.current(n.settled, mark, page)
		if !ok || !slices.Contains(words, furnStand(sides[mark.depth])) {
			continue
		}
		if name := n.nameAt(heading, mark.depth); name != nil {
			names = append(names, regexp.MustCompile(name.pattern()))
		}
	}
	return names
}

// unnamedHeadings is the headings that clear a mark the pattern prints only because no recorded page shows their name,
// while another unnumbered one of their level has a name.
func (n *furnNaming) unnamedHeadings(pattern furnPattern) []string {
	if n == nil {
		return nil
	}
	found, sides := []string{}, n.sides()
	header := pattern.bandExpr("head") + pattern.bandExpr("foot")
	for _, depth := range slices.Sorted(maps.Keys(sides)) {
		unnumbered := slices.DeleteFunc(slices.Clone(n.headings), func(heading furnHeading) bool { return heading.level != depth || heading.number != "" })
		named := func(heading furnHeading) bool { return n.nameAt(heading, depth) != nil }
		if !furnPrintsName(header, sides[depth]) || !slices.ContainsFunc(unnumbered, named) {
			continue
		}
		for _, heading := range unnumbered {
			if n.settled[furnHeadingMark{depth, heading.id}].state == furnUnsettled && !named(heading) {
				found = append(found, "\""+heading.title+"\" (page "+strconv.Itoa(heading.page)+")")
			}
		}
	}
	return found
}
