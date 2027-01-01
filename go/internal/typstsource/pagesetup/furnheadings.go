package pagesetup

import (
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Heads that name the chapter or section (cases 20261217-twoside-page-setup, 20261224-typst-head-names-section): a
// class whose head or foot prints LaTeX's marks has another text on most pages. LaTeX's rule is \leftmark, the last mark
// that stands on the page, and \rightmark, the first one on it, each else the last one before the page. The record says
// what each page printed and the document's headings with their printed pages say what stood there; this file reads the
// headings and how a class writes their names ("CHAPTER 1. ", capitals), furnnames.go which mark each class prints.

// furnHeading is a heading as the marks see it.
type furnHeading struct {
	id            string
	level         int
	number, title string
	page          int  // the page it is printed on
	plain         bool // its title is text alone: no formula, reference or picture
	cut           bool // its recorded title holds the line over it, which is cut off here
	// pieces is the title of a heading that is not plain, as compared, with furnFormula where a formula stands: the recorded
	// title leaves formulas out.
	pieces string
}

// furnHeadings is the document's headings in reading order; nil when one of them has no printed page, so that nobody
// can say which heading a page names.
func furnHeadings(document *paperdoc.Document, printed *PrintedPages) []furnHeading {
	if document == nil || printed == nil {
		return nil
	}
	order := document.MainBlockOrder
	if len(order) == 0 {
		order = document.BlockOrder
	}
	out := []furnHeading{}
	entity := int64(-1)
	for _, id := range order {
		node := document.Nodes[id]
		if node == nil || node.Semantics == nil || !node.Semantics.KindIs("heading") || node.Semantics.HeadingParts == nil || node.Semantics.Level == nil {
			continue
		}
		heading := furnHeadingOf(node)
		if heading.title == "" && heading.pieces == "" {
			continue
		}
		pages := printed.Of(id)
		if len(pages) == 0 {
			return nil
		}
		heading.page = pages[0]
		// Of several blocks of one heading the last is written as the heading (typstheadings).
		if own := node.Semantics.Entity; own != nil && *own == entity {
			out = out[:len(out)-1]
		} else if own != nil {
			entity = *own
		}
		out = append(out, heading)
	}
	return out
}

// furnHeadingOf is one heading node. A chapter's title is recorded with the line over it ("Chapter 1 Real Numbers",
// "—3— Displayed equations"): the number and what stands before it are cut off.
func furnHeadingOf(node *paperdoc.Node) furnHeading {
	parts := node.Semantics.HeadingParts
	heading := furnHeading{id: node.ID, level: int(*node.Semantics.Level), number: parts.Number, plain: true,
		title: strings.Join(strings.Fields(parts.Title), " ")}
	if heading.number == "" && node.Semantics.PrintedNumber != nil {
		heading.number = *node.Semantics.PrintedNumber
	}
	content := strings.Builder{}
	for _, span := range node.Content {
		if span.Type == "text" && span.Text != nil {
			content.WriteString(*span.Text)
		} else if span.Type != "note_reference" {
			heading.plain = false
			content.WriteRune(furnFormula)
		}
	}
	printed := content.String()
	text := strings.ReplaceAll(printed, string(furnFormula), "")
	if heading.number != "" && strings.HasPrefix(furnCompact(text), furnCompact(heading.title)) {
		heading.title, heading.cut = furnWithoutLabel(heading.title, heading.number)
	}
	if !heading.plain {
		heading.pieces = furnPieces(printed, heading.title)
	}
	return heading
}

// furnFormula stands in a title's text for a formula or any other span that is no text.
const furnFormula = '\uFFFC'

// furnPieces is the end of the printed text that holds the title, letters and digits in lower case, its formulas kept.
func furnPieces(printed, title string) string {
	runes := []rune(furnCompact(printed))
	left, at := len([]rune(furnCompact(title))), len(runes)
	for at > 0 && (left > 0 || runes[at-1] == furnFormula) {
		at--
		if runes[at] != furnFormula {
			left--
		}
	}
	return strings.ToLower(strings.Map(func(r rune) rune {
		if r == furnFormula || furnLetterOrDigit(r) {
			return r
		}
		return -1
	}, string(runes[at:])))
}

// furnWithoutLabel cuts the line over a chapter's title off it: its first words up to the number. false when there is none.
func furnWithoutLabel(title, number string) (string, bool) {
	words := strings.Fields(title)
	for index := range words[:min(len(words), 2)] {
		if strings.Trim(words[index], folioPunctuationChars) == number {
			return strings.Join(words[index+1:], " "), true
		}
	}
	return title, false
}

// furnForm is how the heads write the names of the headings of one level: the text before the number, the text between
// number and title, and whether the title is in capitals.
type furnForm struct {
	before, between string
	upper           bool
}

// furnSpaced is a recorded row's text with single spaces, its letters as compared (NFKC).
func furnSpaced(text string) string {
	return strings.Join(strings.Fields(norm.NFKC.String(text)), " ")
}

// furnNameForm reads the heading's name out of a page's head; false when the head does not hold its number and title.
func furnNameForm(head string, heading furnHeading) (furnForm, bool) {
	title := furnSpaced(heading.title)
	for _, upper := range []bool{false, true} {
		if upper {
			title = strings.ToUpper(title)
		}
		at := strings.LastIndex(head, title)
		if at < 0 {
			continue
		}
		before := head[:at]
		number := strings.LastIndex(before, heading.number)
		if heading.number == "" {
			return furnForm{upper: upper}, true
		}
		if number < 0 || strings.ContainsFunc(before[number+len(heading.number):], furnLetterOrDigit) ||
			(number > 0 && strings.ContainsAny(before[number-1:number], ".0123456789")) {
			continue
		}
		return furnForm{before: before[:number], between: before[number+len(heading.number):], upper: upper}, true
	}
	return furnForm{}, false
}

// furnFormKey is the headings that are named alike: of one level, their numbers in figures or in letters ("Chapter 1",
// "Appendix A").
type furnFormKey struct {
	level    int
	lettered bool
}

// formKey is the numbered heading's furnFormKey.
func (h furnHeading) formKey() furnFormKey {
	return furnFormKey{h.level, h.number != "" && !strings.ContainsAny(h.number[:1], "0123456789")}
}

// furnForms is the form of each kind of numbered names. The text before the number is what the heads of all the
// level's headings share there, in whole words: another name may stand before this one.
func furnForms(pages []furnNamedPage, headings []furnHeading) map[furnFormKey]furnForm {
	forms := map[furnFormKey]furnForm{}
	for _, page := range pages {
		for _, heading := range headings {
			if heading.number == "" || !heading.plain || heading.page > page.number {
				continue
			}
			for _, head := range page.heads {
				form, ok := furnNameForm(head, heading)
				if !ok {
					continue
				}
				if known, seen := forms[heading.formKey()]; seen {
					form = furnForm{before: furnSharedEnd(known.before, form.before), between: known.between, upper: known.upper}
				}
				forms[heading.formKey()] = form
			}
		}
	}
	return forms
}

// furnSharedEnd is the longest run of whole words that ends both texts.
func furnSharedEnd(first, second string) string {
	a, b := strings.SplitAfter(first, " "), strings.SplitAfter(second, " ")
	count := 0
	for count < min(len(a), len(b)) && a[len(a)-1-count] == b[len(b)-1-count] {
		count++
	}
	return strings.Join(a[len(a)-count:], "")
}

// name is the heading's name in the heads, its title in capitals when the effect or the form of its level says so;
// false for a numbered heading of a level that no head names.
func (h furnHeading) name(forms map[furnFormKey]furnForm, effect furnEffect) (HeadName, bool) {
	name := HeadName{Before: effect.own, Title: h.title, Upper: effect.state == furnCapitals, Plain: h.plain, Cut: h.cut, pieces: h.pieces}
	if h.number == "" || effect.own != "" {
		return name, true
	}
	form, ok := forms[h.formKey()]
	name.Before, name.Upper = form.before+h.number+form.between, form.upper
	return name, ok
}

// ownName reads the heading's own name off a head that its title ends; false for any other head, and for a title that
// holds a formula.
func (h furnHeading) ownName(head string) (furnEffect, bool) {
	title := furnSpaced(h.title)
	if !h.plain || head == "" {
		return furnEffect{}, false
	}
	if before, ok := strings.CutSuffix(head, title); ok && before != "" {
		return furnEffect{state: furnNames, own: before}, true
	}
	before, ok := strings.CutSuffix(head, strings.ToUpper(title))
	return furnEffect{state: furnCapitals, own: before}, ok && before != ""
}

// HeadName is a heading's name as the page heads print it.
type HeadName struct {
	Before string // the number with the text around it, "" for an unnumbered heading
	Title  string
	Upper  bool // the title is in capitals
	Plain  bool // the title is text alone, else Title leaves its formulas out
	Cut    bool // the heading prints a line with the number over the title
	pieces string
}

// Text is the name as printed, its title in capitals where the heads set it so.
func (n HeadName) Text() string {
	if n.Upper {
		return n.Before + strings.ToUpper(n.Title)
	}
	return n.Before + n.Title
}

// pattern matches the name as a head prints it, letters and digits in lower case (furnFold), a formula by any text of
// no great length.
func (n HeadName) pattern() string {
	if n.Plain || n.pieces == "" {
		return regexp.QuoteMeta(furnFold(n.Text()))
	}
	return regexp.QuoteMeta(furnFold(n.Before)) + strings.ReplaceAll(regexp.QuoteMeta(n.pieces), string(furnFormula), `.{0,40}`)
}

// furnNamedPage is a recorded page as its heads are read: the texts its head may be once its folio is left out (a head
// "2 PHYSICS GOALS 2" begins and ends with the folio's number).
type furnNamedPage struct {
	number int
	heads  []string
}

// furnNamedPages is the recorded pages after the first in page order.
func furnNamedPages(record furnRecord, pageNumbers map[int64]string) []furnNamedPage {
	pages := []furnNamedPage{}
	for number, rows := range record {
		if number > 1 {
			folio, _ := normalizedPageLabel(pageNumbers, number-1)
			pages = append(pages, furnNamedPage{number: number, heads: furnHeadsWithout(rows, folio)})
		}
	}
	slices.SortFunc(pages, func(a, b furnNamedPage) int { return a.number - b.number })
	return pages
}

// furnHeadsWithout is the rows' text without the folio: a row that is the folio alone, else the folio at the text's
// beginning or end; the whole text when the folio stands at neither.
func furnHeadsWithout(rows []string, folio string) []string {
	kept := []string{}
	alone := false
	for _, row := range rows {
		if text := furnSpaced(row); text == folio && !alone {
			alone = true
		} else {
			kept = append(kept, text)
		}
	}
	text := strings.Join(kept, " ")
	if alone || folio == "" {
		return []string{text}
	}
	heads := []string{}
	if rest, ok := strings.CutPrefix(text, folio+" "); ok {
		heads = append(heads, rest)
	}
	if rest, ok := strings.CutSuffix(text, " "+folio); ok {
		heads = append(heads, rest)
	}
	if len(heads) == 0 {
		return []string{text}
	}
	return heads
}
