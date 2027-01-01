package typstheadings

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// A printed contents list (\tableofcontents) reads as paragraphs, each the words of a heading and the page LaTeX set it
// on. Typst breaks the pages elsewhere, so an entry names the page its heading stands on in Typst, at the right edge,
// links to it and is set in as deep as its heading.

// contentsEntry is an entry of the list: the heading it copies and where its page number starts, in marked text.
type contentsEntry struct {
	heading string
	depth   int
	end     int
	number  string // the page as the entry prints it
}

// contentsList is the document's printed contents list: its entries by paragraph, and the anchor of each heading an
// entry leads to that has no label of its own.
type contentsList struct {
	entries map[string]contentsEntry
	anchors map[string]string
}

var (
	contentsTitle = regexp.MustCompile(`^(?i:table of )?(?i:contents)\pP*$`)
	// contentsLine splits an entry into the words of its heading, leaders and its page number.
	contentsLine = regexp.MustCompile(`^(\s*\S(?:.*?\S)?)[\s.·…]*\s(\d{1,4}|[ivxlcdm]{1,7})\s*$`)
	// closingStop is a period or leader at the end of a number or of a title.
	closingStop = regexp.MustCompile(`[.·…]+(?:\s|$)`)
	// bareAppendix is the title of an appendix without its letter, "Appendix Formal type theory" (books/0007).
	bareAppendix = regexp.MustCompile(`(?i)^\s*appendix\s+\S`)
)

// maxContentsLine: a longer paragraph is text.
const maxContentsLine = 200

// contentsRule prints the page as the page's own foot does: its place in the document and the offset of LaTeX's numbers,
// nothing for a page before the first numbered one.
const contentsRule = `#let ltd-toc(target, depth, body) = context block(width: 100%%, above: par.leading, below: par.leading, pad(left: depth * 1.5em, {
  set par(first-line-indent: 0pt)
  let page = locate(target).page() + %s
  grid(columns: (1fr, auto), column-gutter: 1em, link(target, body), align(bottom, if page > 0 { str(page) }))
}))`

// ContentsRule is the function the entries of the contents list are written with; "" for a document without one.
func ContentsRule(ctx *core.Ctx) string {
	if len(headings(ctx).contents.entries) == 0 {
		return ""
	}
	return fmt.Sprintf(contentsRule, ctx.Page.FolioShift())
}

// indexContents finds the entries of the printed contents list: the paragraphs behind its title that end in a page
// number and copy the words of one heading only.
func indexContents(ctx *core.Ctx) contentsList {
	list := contentsList{entries: map[string]contentsEntry{}, anchors: map[string]string{}}
	byWords, byNumber := headingsByWords(ctx), headingsByNumber(ctx)
	listed := false
	var order []string
	for _, id := range ctx.Doc.Document.MainBlockOrder {
		node := ctx.Node(id)
		if node == nil {
			continue
		}
		words := []rune(markup.Marked(node))
		if contentsTitle.MatchString(strtext.Strip(string(words))) {
			listed = true
			continue
		}
		if !listed || node.Type != "paragraph" || len(words) > maxContentsLine {
			listed = listed && node.Type != "paragraph" && node.Type != "heading"
			continue
		}
		entry, ok := contentsEntryOf(ctx, node, byWords, byNumber)
		if !ok {
			continue
		}
		list.entries[id], order = entry, append(order, id)
	}
	order = list.inOrder(ctx, order)
	if order = list.onTheirPages(ctx, order); len(order) == 0 {
		return contentsList{}
	}
	top := 0
	for _, id := range order {
		heading := list.entries[id].heading
		if level := headings(ctx).headingInfo[heading].level; top == 0 || level < top {
			top = level
		}
		if ctx.Labels.Own(heading) == "" && list.anchors[heading] == "" {
			list.anchors[heading] = fmt.Sprintf("ltd-toc-%d", len(list.anchors)+1)
		}
	}
	for id, entry := range list.entries {
		entry.depth = headings(ctx).headingInfo[entry.heading].level - top
		list.entries[id] = entry
	}
	return list
}

// inOrder takes the entries out that name a heading out of the order of the list, and is the rest.
func (l contentsList) inOrder(ctx *core.Ctx, entries []string) []string {
	at := map[string]int{}
	for place, id := range ctx.Doc.Document.MainBlockOrder {
		at[id] = place
	}
	places := make([]int, len(entries))
	for index, id := range entries {
		places[index] = at[l.entries[id].heading]
	}
	var kept []string
	for index, out := range paperdoc.OutOfOrder(places) {
		if out {
			delete(l.entries, entries[index])
			continue
		}
		kept = append(kept, entries[index])
	}
	return kept
}

// onTheirPages is the entries, nil when their numbers are not those of the pages their headings stand on for more than half of them: a line
// "Sodium 23" under "Contents" is one of the text. In a list that names pages, an entry with another number is taken out: its words are
// the short title of another heading, \chapter[Results]{Preliminary results} before \chapter*{Results}. Roman numbers are not compared,
// nor any where the print is not known; a list with nothing but Roman ones is text too, "Sample x".
func (l contentsList) onTheirPages(ctx *core.Ctx, entries []string) []string {
	right, roman := 0, 0
	var kept, wrong []string
	for _, id := range entries {
		number, err := strconv.Atoi(l.entries[id].number)
		pages := ctx.Page.Printed.Of(l.entries[id].heading)
		switch {
		case len(pages) > 0 && err == nil && number != pages[0]+ctx.Page.FolioOffset:
			wrong = append(wrong, id)
			continue
		case len(pages) > 0 && err == nil:
			right++
		case len(pages) > 0:
			roman++
		}
		kept = append(kept, id)
	}
	if len(wrong) >= max(right, 1) || (right == 0 && roman > 0) {
		return nil
	}
	for _, id := range wrong {
		delete(l.entries, id)
	}
	return kept
}

// contentsEntryOf is the entry a paragraph is: it copies the words of a heading, or its number where its page is right too: the short title of
// \chapter[Grids]{Grids: closest pairs}, or "II More" over "Part II More".
func contentsEntryOf(ctx *core.Ctx, node *paperdoc.Node, byWords, byNumber map[string]string) (contentsEntry, bool) {
	match := contentsLine.FindStringSubmatch(markup.Marked(node))
	if match == nil {
		return contentsEntry{}, false
	}
	end := len([]rune(match[1]))
	heading := byWords[contentsWords(ctx, markup.TakeText(node.Content, end))]
	if first := strings.Fields(match[1]); heading == "" && len(first) > 1 {
		numbered := byNumber[strings.TrimRight(first[0], ".")]
		pages := ctx.Page.Printed.Of(numbered)
		if number, err := strconv.Atoi(match[2]); err == nil && len(pages) > 0 && number == pages[0]+ctx.Page.FolioOffset {
			heading = numbered
		}
	}
	return contentsEntry{heading: heading, end: end, number: match[2]}, heading != ""
}

// headingsByWords: the headings by their words; "" for words that two of them have.
func headingsByWords(ctx *core.Ctx) map[string]string {
	found := map[string]string{}
	for _, id := range ctx.Doc.Document.MainBlockOrder {
		if headings(ctx).headingInfo[id] == nil {
			continue
		}
		words := contentsWords(ctx, markup.TakeText(ctx.Node(id).Content, headingEnd(ctx, id)))
		if _, taken := found[words]; taken {
			id = ""
		}
		found[words] = id
	}
	delete(found, "")
	return found
}

// headingsByNumber: the headings by the numbers they print; "" for a number that two of them have. An appendix whose opening prints no letter
// has it in the list alone, by its order.
func headingsByNumber(ctx *core.Ctx) map[string]string {
	found := map[string]string{}
	letter := 'A'
	for _, id := range ctx.Doc.Document.MainBlockOrder {
		node := ctx.Node(id)
		if headings(ctx).headingInfo[id] == nil {
			continue
		}
		number := ""
		if node.Semantics != nil {
			number = strings.TrimRight(strtext.PtrText(node.Semantics.PrintedNumber), ".")
		}
		if (number == "" || strings.EqualFold(number, "appendix")) && bareAppendix.MatchString(markup.Marked(node)) {
			number = string(letter)
			letter++
		}
		if _, taken := found[number]; taken {
			id = ""
		}
		found[number] = id
	}
	delete(found, "")
	return found
}

// headingEnd: where a heading's title ends in its marked text: a run-in one's text goes on in its paragraph.
func headingEnd(ctx *core.Ctx, id string) int {
	if info := headings(ctx).headingInfo[id]; info.runin {
		return info.titleEnd
	}
	return len([]rune(markup.Marked(ctx.Node(id))))
}

// contentsWords: the words of a heading or of the entry that copies it, without spaces, closing periods and capitals,
// which the classes set differently in the two.
func contentsWords(ctx *core.Ctx, spans []*paperdoc.Span) string {
	var words strings.Builder
	for _, span := range spans {
		switch span.Type {
		case "text":
			words.WriteString(strtext.PtrText(span.Text))
		case "math":
			words.WriteString(ctx.MathText(span))
		}
	}
	text := closingStop.ReplaceAllString(words.String(), " ")
	return strings.ToLower(strings.Map(func(char rune) rune {
		if unicode.IsSpace(char) {
			return -1
		}
		return char
	}, text))
}

// contentsAnchor is the anchor an entry of the contents list leads to, behind the markup it is set on; "" for a heading
// that needs none.
func contentsAnchor(ctx *core.Ctx, id, on string) string {
	anchor := headings(ctx).contents.anchors[id]
	if anchor == "" {
		return ""
	}
	return on + "<" + anchor + ">"
}

// ContentsEntry is the markup of an entry of the printed contents list; "" for any other paragraph.
func ContentsEntry(ctx *core.Ctx, env core.Env, node *paperdoc.Node) string {
	entry, ok := headings(ctx).contents.entries[node.ID]
	if !ok {
		return ""
	}
	target := headings(ctx).contents.anchors[entry.heading]
	if target == "" {
		target = ctx.Labels.Typst(ctx.Labels.Own(entry.heading))
	}
	body := strtext.Strip(ctx.Renderer().Inline(ctx, markup.TakeText(node.Content, entry.end), node.ID, 0, env))
	return fmt.Sprintf("#ltd-toc(<%s>, %d)[%s]", target, entry.depth, strtext.ProtectStart(body))
}
