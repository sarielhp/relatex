package pagetext

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Each printed link is on the page with the same words, and leads to what the print shows at its destination; an
// address outside is the same (links.rb). A link that only the page has is not reported: the page links what a
// print without hyperref does not.

const (
	// How many pieces of the destination's line are looked for in the target, and the share of them that must be
	// there.
	linePieces = 5
	lineShare  = 0.6
	// A target as large as a chapter holds every line: the line stands near the head of what is led to, and a
	// number at the head of a heading or a caption or at the end of a display.
	targetHead = 60
	targetNear = 600
	targetTail = 30
	// A line with this many letters is no chance find.
	wholeLine = 8
	// A number that links to one place on this many pages, and this share of them, is part of the running head.
	runningPages = 4
	runningShare = 0.75
)

var (
	// A citation's target is told by the entry's own line. Any other target may be told by the link's own words.
	citation = regexp.MustCompile(`^cite\.`)
	// A short number or a single sign is matched whole: «1» stands in many links.
	plainNumber = regexp.MustCompile(`^\d+$`)
	shortNumber = regexp.MustCompile(`^\d{1,2}$`)
	// The year of a citation, «2017b», is half of a link as «2017» is.
	year = regexp.MustCompile(`^\d{4}\p{L}?$`)
)

// What a link's words or destination say of where it is to lead.
var (
	// A link to a printed page: the page has its own (decision 109).
	pageDest  = regexp.MustCompile(`^page\.`)
	label     = regexp.MustCompile(`^(fig|figure|table|tab|section|sec|eq|equation|theorem|lemma|algorithm|appendix|app)s?$`)
	prefix    = regexp.MustCompile(`^(fig|figure|table|tab|section|sec|eq|equation|theorem|lemma|algorithm|appendix|app)s?(\d|$)`)
	appendix  = regexp.MustCompile(`^app(?:endix)?([a-z])$`)
	letterOrN = regexp.MustCompile(`[\p{L}\d]`)
	letter    = regexp.MustCompile(`\p{L}`)
)

// What tells the panel of a figure, the figure or table itself, and an address outside the page.
var (
	// A panel of a figure («3a», «3(b)»): the print's destination is the figure's or the panel's.
	panel         = regexp.MustCompile(`^\(?(\d+(?:\.\d+)?)\s*\(?([a-z])\)?$`)
	furtherNumber = regexp.MustCompile(`^([\d.]\d|\d)`)
	float         = regexp.MustCompile(`^(sub)?(figure|table)\.`)
	// «(see Figure 4)» names the figure.
	seeAlso = regexp.MustCompile(`^\(?see\s*(\p{Lu})`)
	scheme  = regexp.MustCompile(`^(https?:/{0,2}((dx\.)?doi\.org/)?|mailto:/*|doi:)`)
)

// What tells a caption.
var (
	// The first word of a caption, and a line that begins one.
	captionWord   = regexp.MustCompile(`^(?i:fig(ure|\.)?|table)$`)
	captionNumber = regexp.MustCompile(`^\p{L}+\.?\s*([A-Z]\.?)?(\d|[IVX]+\b)`)
)

// ShownLink is a link of the page (drawn_text.js). Added: the page has it on purpose. Target is what stands where
// it leads within the page, nil for an address.
type ShownLink struct {
	Text   string  `json:"text"`
	Href   string  `json:"href"`
	Added  bool    `json:"added"`
	Target *string `json:"target"`
	// Caption is that of the figure or table the link leads to, "" at any other place.
	Caption string `json:"caption"`
}

// PrintedLink is a link of the ordinary PDF: the printed characters under its rectangle and the line where it
// leads, with other readings of that place, or the address it opens.
type PrintedLink struct {
	Page  int      `json:"page"`
	Words string   `json:"words"`
	Dest  string   `json:"dest"`
	URI   string   `json:"uri"`
	Line  string   `json:"line"`
	Else  []string `json:"else,omitempty"`
	// Around is the whole line, of a place in the middle of one.
	Around string `json:"around,omitempty"`
}

type linked struct {
	key, href string
	target    *string
	used      bool
	caption   string
}

func linkAtoms(text string) []string {
	var found []string
	for _, one := range atomsOf(strings.Fields(text)) {
		if letterOrN.MatchString(one.key) {
			found = append(found, one.key)
		}
	}
	return found
}

// linkKey is letters and digits alone: the page sets an author and a year with its own brackets and commas.
func linkKey(text string) string { return strings.Join(linkAtoms(text), "") }

// address is an address without its scheme, nor the resolver of a DOI, which the page adds where the author left it out, and
// without spaces around it; its percent escapes are read.
func address(text string) string {
	var plain strings.Builder
	for at := 0; at < len(text); at++ {
		if text[at] == '%' && at+2 < len(text) {
			if value, err := strconv.ParseUint(text[at+1:at+3], 16, 8); err == nil {
				plain.WriteByte(byte(value))
				at += 2
				continue
			}
		}
		plain.WriteByte(text[at])
	}
	return strings.TrimSuffix(scheme.ReplaceAllString(strings.TrimSpace(strings.ToValidUTF8(plain.String(), "")), ""), "/")
}

func start(text string, length int) string {
	runes := []rune(text)
	return string(runes[:min(len(runes), length)])
}

func end(text string, length int) string {
	runes := []rune(text)
	return string(runes[max(len(runes)-length, 0):])
}

func linkFindings(printed []PrintedLink, onPage []ShownLink) []finding {
	var shown []*linked
	held := map[string]bool{}
	for _, own := range onPage {
		if !own.Added {
			shown = append(shown, &linked{linkKey(own.Text), own.Href, own.Target, false, own.Caption})
			held[address(own.Href)] = true
		}
	}
	var found, inner []finding
	told, printed := map[string]bool{}, contentsOut(runningOut(joinBroken(printed)))
	for _, link := range printed {
		if link.URI == "mailto:" {
			continue // an address the author left empty (papers3/0718)
		}
		if link.URI != "" {
			if !told[link.URI] && !held[address(link.URI)] {
				found = append(found, finding{kind: "link", text: "the address «" + link.URI + "» of «" + link.Words + "» is on no link of the page", page: link.Page})
			}
			told[link.URI] = true
			continue
		}
		if link.Dest != "" && !pageDest.MatchString(link.Dest) {
			if one, ok := insideLink(link, shown); ok {
				inner = append(inner, one)
			}
		}
	}
	return append(found, inner...)
}

// joinBroken joins the two areas of a link whose word is broken at the end of a line, «Fig-» and «ure 1».
func joinBroken(printed []PrintedLink) []PrintedLink {
	var found []PrintedLink
	for _, link := range printed {
		if last := len(found) - 1; last >= 0 && link.Dest != "" && found[last].Dest == link.Dest && strings.HasSuffix(found[last].Words, "-") {
			found[last].Words = strings.TrimSuffix(found[last].Words, "-") + link.Words
			continue
		}
		found = append(found, link)
	}
	return found
}

// runningOut leaves out the link of the running head to the last page, «1 of 8»: the same number to the same place on nearly
// every page.
func runningOut(printed []PrintedLink) []PrintedLink {
	type place struct{ words, dest string }
	pages, last := map[place]map[int]bool{}, 0
	for _, link := range printed {
		at := place{link.Words, link.Dest}
		if pages[at] == nil {
			pages[at] = map[int]bool{}
		}
		pages[at][link.Page], last = true, max(last, link.Page)
	}
	return slices.DeleteFunc(slices.Clone(printed), func(link PrintedLink) bool {
		on := len(pages[place{link.Words, link.Dest}])
		return link.Dest != "" && plainNumber.MatchString(link.Words) && on >= runningPages && float64(on) >= runningShare*float64(last)
	})
}

// contentsEntries is how many page numbers in a row make a list of contents.
const contentsEntries = 5

// headingDest is the place of a heading, with its own number.
var headingDest = regexp.MustCompile(`^(?:part|chapter|(?:sub)*section|appendix)\*?\.(.+)$`)

// contentsOut leaves out the page numbers of a list of contents whose titles are no links in print (linktocpage, papers6/1455): numbers in
// a row that never fall, each to another heading, and most of them not the heading's own number, as "Sections 2, 3 and 4" has it. The list of
// the page has its links on the titles.
func contentsOut(printed []PrintedLink) []PrintedLink {
	var kept []PrintedLink
	for first := 0; first < len(printed); {
		last := first + contentsRun(printed[first:])
		if last-first < contentsEntries {
			last = first + 1
			kept = append(kept, printed[first])
		}
		first = last
	}
	return kept
}

// contentsRun is how many of the first links are the page numbers of a list of contents, 0 for none.
func contentsRun(printed []PrintedLink) int {
	seen, before, length, pages := map[string]bool{}, 0, 0, 0
	for _, link := range printed {
		heading := headingDest.FindStringSubmatch(link.Dest)
		number, err := strconv.Atoi(strings.TrimSpace(link.Words))
		if heading == nil || err != nil || number < before || seen[link.Dest] || link.Page != printed[0].Page {
			break
		}
		seen[link.Dest], before = true, number
		length++
		if heading[1] != strconv.Itoa(number) {
			pages++
		}
	}
	if 2*pages <= length {
		return 0
	}
	return length
}

func insideLink(link PrintedLink, shown []*linked) (finding, bool) {
	words := linkKey(link.Words)
	if words == "" {
		return finding{}, false
	}
	held := holding(words, shown)
	if len(held) == 0 {
		return finding{kind: "link", text: "the link «" + link.Words + "» (to «" + start(link.Line, 60) + "») is not on the page", page: link.Page}, true
	}
	if slices.ContainsFunc(held, func(own *linked) bool { return leadsRight(link, own) }) {
		return finding{}, false
	}
	wrong := held[max(slices.IndexFunc(held, func(own *linked) bool { return !own.used }), 0)]
	wrong.used = true
	target := ""
	if wrong.target != nil {
		target = *wrong.target
	}
	return finding{kind: "target", text: "«" + link.Words + "» leads in print to «" + start(link.Line, 60) + "», on the page to «" + start(target, 60) + "»",
		page: link.Page}, true
}

func holding(words string, shown []*linked) []*linked {
	choose := func(keep func(*linked) bool) []*linked {
		var found []*linked
		for _, own := range shown {
			if keep(own) {
				found = append(found, own)
			}
		}
		return found
	}
	// A link with the very words answers for them. A year alone is half of a link that holds its author too, so
	// it is not answered by equal words alone.
	equal := choose(func(own *linked) bool { return own.key == words })
	if shortNumber.MatchString(words) || (len(equal) > 0 && letter.MatchString(words) && !year.MatchString(words)) {
		return equal
	}
	held := choose(func(own *linked) bool { return strings.Contains(own.key, words) })
	if len(held) > 0 {
		return held
	}
	if same := choose(func(own *linked) bool { return sameSigns(words, own.key) }); len(same) > 0 {
		return same
	}
	// The page may link the number alone where the print's rectangle holds its label too («Fig. 2»).
	return choose(func(own *linked) bool {
		return own.key != "" && strings.HasSuffix(words, own.key) && label.MatchString(strings.TrimSuffix(words, own.key))
	})
}

// sameStart is how many first signs of a link's words are the same where only the order of its last ones differs.
const sameStart = 12

// sameSigns is whether two links have the same signs and the same beginning: print sets the exponent of a formula before its index, the page
// behind it (papers/0042, "... involving F^ani_h").
func sameSigns(one, other string) bool {
	first, second := []rune(one), []rune(other)
	if len(first) != len(second) || len(first) <= sameStart || !slices.Equal(first[:sameStart], second[:sameStart]) {
		return false
	}
	slices.Sort(first)
	slices.Sort(second)
	return slices.Equal(first, second)
}

func leadsRight(link PrintedLink, shown *linked) bool {
	expected := linkAtoms(link.Line)
	expected = expected[:min(len(expected), linePieces)]
	if shown.target == nil || (len(expected) == 0 && citation.MatchString(link.Dest)) {
		return true
	}
	if equationNumber.MatchString(link.Line) {
		return strings.Contains(*shown.target, link.Line) || named(link, shown)
	}
	there := map[string]int{}
	for _, one := range linkAtoms(start(*shown.target, targetNear)) {
		there[one]++
	}
	found := 0
	for _, one := range expected {
		if there[one] > 0 {
			there[one]--
			found++
		}
	}
	if len(expected) > 0 && float64(found) >= float64(float64(len(expected))*lineShare) ||
		readsElse(link, *shown.target) || readsElse(link, shown.caption) || standsIn(link, *shown.target) || endsAt(link, *shown.target) {
		return true
	}
	return !citation.MatchString(link.Dest) && (named(link, shown) || panelNamed(link, shown))
}

// endsAt is whether the paragraph the page leads to ends as the printed one that a destination stands at the end of, before a display: only its
// last words, often two or three, or the sign that ends it stand in the line.
func endsAt(link PrintedLink, target string) bool {
	if len(linkAtoms(link.Line)) > 0 {
		return false
	}
	if last := linkKey(link.Around); last != "" {
		return strings.HasSuffix(linkKey(target), last)
	}
	sign := strings.TrimSpace(link.Line)
	return sign != "" && strings.HasSuffix(strings.TrimSpace(target), sign)
}

// longLine is how many letters of a printed line tell a paragraph from the others.
const longLine = 25

// standsIn is whether the paragraph the page leads to holds the line of print that the destination stands in the middle of.
func standsIn(link PrintedLink, target string) bool {
	own := linkKey(link.Around)
	return len(own) >= longLine && strings.Contains(linkKey(target), own)
}

// readsElse is whether the page's target has the line of the print's as a whole, letter by letter (the cells of a table's row stand without
// a space between them), or one of its other readings.
func readsElse(link PrintedLink, target string) bool {
	there := linkKey(start(target, targetNear))
	return !citation.MatchString(link.Dest) && slices.ContainsFunc(append([]string{link.Line}, link.Else...), func(line string) bool {
		own := linkKey(line)
		return len(own) >= wholeLine && strings.Contains(there, own)
	})
}

// panelNamed: a link to a panel is right at the panel itself, whose caption begins with its letter, and at the
// figure that holds it, whose caption names the number.
func panelNamed(link PrintedLink, shown *linked) bool {
	parts := panel.FindStringSubmatch(strings.TrimSpace(link.Words))
	if parts == nil {
		parts = panel.FindStringSubmatch(prefix.ReplaceAllString(linkKey(link.Words), "$2")) // «Figure 1d»
	}
	if parts == nil || !float.MatchString(link.Dest) {
		return false
	}
	if strings.HasPrefix(strings.TrimLeft(*shown.target, " \t\n\v\f\r"), "("+parts[2]+")") {
		return true
	}
	// The number is not followed by a further digit, nor by a dot and one.
	caption := regexp.MustCompile(`\b(Figure|Fig\.|FIG\.|Table)\s*` + regexp.QuoteMeta(parts[1]))
	return slices.ContainsFunc(caption.FindAllStringIndex(*shown.target, -1), func(at []int) bool {
		return !furtherNumber.MatchString(start((*shown.target)[at[1]:], 2))
	})
}

// named is whether the target shows the link's words, or its number without the word before it («Section 2» leads
// to «2. Results»).
func named(link PrintedLink, shown *linked) bool {
	words := linkKey(seeAlso.ReplaceAllString(link.Words, "$1"))
	target := linkKey(start(*shown.target, targetHead)) + " " + linkKey(end(*shown.target, targetTail))
	if parts := appendix.FindStringSubmatch(words); parts != nil && strings.HasPrefix(target, parts[1]) {
		return true // «Appendix A» leads to «A. Sizes»
	}
	return slices.ContainsFunc([]string{words, prefix.ReplaceAllString(words, "$2")}, func(own string) bool {
		return own != "" && strings.Contains(target, own)
	})
}
