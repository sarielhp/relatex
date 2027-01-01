package htmlkit

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The kind of the thing a label numbers (decision 111, amendment 7). A label's target is a block, and what stands around
// the block need not be what the number counts: "23" of a program line in Figure 3 was "Figure 23", the 3.2 of an equation
// in a section "Section 3.2". So a node gives the kind only when the number is its own: the label was set under the node's
// counter, or the node prints the number. A counter can mislead (a \tag leaves the section's in force, algorithm2e's
// caption its line counter), so what a node prints comes first. When no node owns the number the counter's own word names
// it, and when the counter says nothing the reference keeps its plain number.

const (
	equationKind, lineKind, itemKind       = "Equation", "Line", "Item"
	figureKind, tableKind                  = "Figure", "Table"
	algorithmKind, listingKind             = "Algorithm", "Listing"
	partKind, chapterKind, sectionKind     = "Part", "Chapter", "Section"
	footnoteKind, endnoteKind, codeElement = "Footnote", "Endnote", "code"
)

// counterKinds are the kinds the counters of LaTeX and the common packages count.
var counterKinds = map[string]string{
	"equation": equationKind, "figure": figureKind, "subfigure": figureKind, "table": tableKind, "subtable": tableKind,
	"deluxe@table@num": tableKind,
	"algorithm":        algorithmKind, "algocf": algorithmKind, "lstlisting": listingKind, "listing": listingKind,
	"part": partKind, "chapter": chapterKind, "section": sectionKind, "subsection": sectionKind, "subsubsection": sectionKind,
	"paragraph": sectionKind, "subparagraph": sectionKind,
	"footnote": footnoteKind, "mpfootnote": footnoteKind, "endnote": endnoteKind,
	"ALG@line": lineKind, "ALC@line": lineKind, "AlgoLine": lineKind, captionLine: lineKind, "lstnumber": lineKind,
	"FancyVerbLine": lineKind, "linenumber": lineKind,
}

const (
	digits      = "0123456789"
	captionLine = "algocfline" // the line algorithm2e steps for a caption, and the counter of a label there
)

var (
	headingKinds = []string{partKind, chapterKind, sectionKind}
	floatKinds   = []string{figureKind, tableKind, algorithmKind, listingKind}
	// enumCounter is a counter of enumerate, enumitem or paralist.
	enumCounter = regexp.MustCompile(`^(compact)?enum`)
	// listCounter is a counter of a list the document defines (enumitem's \newlist names its counters so).
	listCounter = regexp.MustCompile(`(i{1,3}|iv)$`)
	// headNumber is where a caption's printed head ends its words: "Algorithm" of "Algorithm 1", "TABLE" of "TABLE II".
	// headEnd is what a caption's head ends with after its number ("Fig. 7.—"), joinedHead one without a space ("Fig.3").
	headEnd    = regexp.MustCompile(`[\s.:,;\pPd]+$`)
	joinedHead = regexp.MustCompile(`^\pL{2,}\.?(\d.*)$`)
	headNumber = regexp.MustCompile(`^(\pL[\pL ]*?)\.?\s+[^\s]*$`)
)

// labelled is what is known of a label: its target, its number compared as printed numbers are, its counter and that
// counter's word.
type labelled struct {
	target, number, counter, word string
}

func (n *ReferenceNames) labelled(label, target string) labelled {
	known := labelled{target: target}
	if entry := n.doc.Labels[label]; entry != nil {
		known.counter = entry.Counter
		if entry.Number != nil {
			known.number = bareNumber(*entry.Number)
		}
	}
	known.word = counterKinds[known.counter]
	if enumCounter.MatchString(known.counter) {
		known.word = itemKind
	}
	return known
}

// bareNumber is a printed number without the brackets, spaces and marks around it and without its case or letter shapes.
func bareNumber(text string) string {
	text = strings.Join(strings.Fields(norm.NFKC.String(text)), "")
	return strings.ReplaceAll(strings.ToLower(strings.Trim(text, "()[].:,;")), "\u2217", "*")
}

// prints is whether text holds the number as a word of its own.
func (l labelled) prints(text *string) bool {
	return text != nil && l.number != "" && slices.ContainsFunc(append(strings.Fields(*text), *text), func(word string) bool {
		return bareNumber(word) == l.number
	})
}

// Kind is the kind of the thing label numbers: a theorem's title (fixed false), or a fixed English word or a float's own
// printed word (fixed true), or "" when nothing says it. A theorem without a title names nothing.
func (n *ReferenceNames) Kind(label, target string) (kind string, fixed bool) {
	known, parents := n.labelled(label, target), n.Parents()
	id := target
	for seen := 0; id != "" && seen <= len(n.doc.Nodes); seen++ {
		node := n.doc.Nodes[id]
		if node == nil {
			break
		}
		if kind, owns := n.owned(id, node, known); owns {
			return kind, node.Type != "theorem"
		}
		id = parents[id]
	}
	switch {
	case slices.Contains(headingKinds, known.word):
		return "", false
	case known.word != "":
		return known.word, true
	}
	return n.theoremOf(known.counter), false
}

// owned is a node's kind and whether the label's number is the node's own.
func (n *ReferenceNames) owned(id string, node *paperdoc.Node, known labelled) (kind string, owns bool) {
	switch node.Type {
	case "paragraph":
		if runInHeading(node) {
			return known.heading(node)
		}
		return lineKind, n.codeLine(id, node, known)
	case "display_math", "math_row":
		return equationKind, known.word == equationKind || known.tagged(node)
	case "list_item":
		return itemKind, known.word == itemKind || known.word == "" && listCounter.MatchString(known.counter) && len(n.counterTitles()[known.counter]) == 0
	case "note":
		// \footnote leaves the counter in force and sets the number alone.
		return NoteName(node), known.word == footnoteKind || known.word == endnoteKind || !known.counted() && known.prints(node.Number)
	case "theorem":
		return theoremTitle(node), known.theorem(node)
	case "figure_float", "table_float":
		return n.floatKind(id, node, known)
	case "heading", "section":
		return known.heading(node)
	}
	return "", false
}

// codeLine is whether a block is a line of a program that opens with the label's number.
func (n *ReferenceNames) codeLine(id string, node *paperdoc.Node, known labelled) bool {
	parent := n.doc.Nodes[n.Parents()[id]]
	if parent == nil || parent.Type != codeElement || known.word != "" && known.word != lineKind {
		return false
	}
	words := strings.Fields(shownText(node))
	return len(words) > 0 && known.number != "" && bareNumber(words[0]) == known.number
}

// counted is whether the label's counter counts something other than headings, whose counters stay in force where a
// \tag or a \footnote sets the number.
func (l labelled) counted() bool { return l.word != "" && !slices.Contains(headingKinds, l.word) }

// tagged is whether a display or a row of one prints the number as its tag. A tag set in math is not read: it is taken
// for the display's when the counter counts nothing else.
func (l labelled) tagged(node *paperdoc.Node) bool {
	if node.Type == "math_row" {
		return l.prints(node.Tag)
	}
	text := shownText(node)
	if l.prints(&text) {
		return true
	}
	open := strings.IndexByte(text, '(')
	return !l.counted() && open >= 0 && strings.Contains(text[open:], formulaPlace)
}

// theorem is whether a theorem-like environment's number is the label's: it steps the label's counter, or its printed head
// holds the number and the counter is no other thing's. A head with another number refuses a counter it shares
// (\newtheorem{lemma}[equation]{Lemma}).
func (l labelled) theorem(node *paperdoc.Node) bool {
	if node.Semantics == nil {
		return false
	}
	head := node.Semantics.PrintedHead
	if node.Semantics.Counter != nil && l.counter != "" && *node.Semantics.Counter == l.counter {
		return l.word == "" || head == nil || l.prints(head)
	}
	return l.word == "" && l.prints(head)
}

func theoremTitle(node *paperdoc.Node) string {
	if node.Semantics == nil || node.Semantics.Title == nil {
		return ""
	}
	title := strings.TrimRight(strings.TrimSpace(*node.Semantics.Title), ".:")
	if head := node.Semantics.PrintedHead; head != nil && title != "" {
		title, _, _ = PrintedTitle(title, *head)
	}
	return title
}

// theoremOf is the title of the theorem-like environments that step the counter, "" when there are none or several titles
// share it ("Lemma" and "Theorem" on one count): the kind of a lemma the model holds as plain paragraphs.
func (n *ReferenceNames) theoremOf(counter string) string {
	titles := n.counterTitles()[counter]
	if len(titles) == 1 {
		return titles[0]
	}
	return ""
}

// counterTitles are the titles of the document's theorem-like environments by the counter they step, read once.
func (n *ReferenceNames) counterTitles() map[string][]string {
	if n.titles != nil {
		return n.titles
	}
	n.titles = map[string][]string{}
	for _, node := range n.doc.Nodes {
		if node == nil || node.Type != "theorem" || node.Semantics == nil || node.Semantics.Counter == nil || *node.Semantics.Counter == "" {
			continue
		}
		counter, title := *node.Semantics.Counter, theoremTitle(node)
		if !slices.Contains(n.titles[counter], title) {
			n.titles[counter] = append(n.titles[counter], title)
		}
	}
	return n.titles
}

// floatKind is the word a float's caption prints before the label's number ("Algorithm 1" in a figure is an algorithm),
// or the word of the float's counter. A line, an item or an equation inside a float has its own number.
func (n *ReferenceNames) floatKind(id string, node *paperdoc.Node, known labelled) (kind string, owns bool) {
	float, captions := slices.Contains(floatKinds, known.word), n.captions(id, node)
	for _, caption := range captions {
		// algorithm2e leaves its caption's own counter there; the counter of a line in force is a line's, on the caption's block or not.
		inside := (known.word != lineKind || known.counter == captionLine) && n.within(known.target, caption)
		if known.prints(n.doc.Nodes[caption].Semantics.PrintedHead) && (float || known.word == "" || inside) {
			return captionWord(*n.doc.Nodes[caption].Semantics.PrintedHead, node.Type), true
		}
	}
	part := func(caption string) bool { return known.partOf(*n.doc.Nodes[caption].Semantics.PrintedHead) }
	if float && len(captions) > 0 && !slices.ContainsFunc(captions, part) {
		return "", true // the number of something in the float that left the float's counter in force: no kind is known
	}
	return known.word, float
}

// partOf is whether the number is that of the float with this printed head, or of a part of it: 3, 3a or 3(b) of "Fig.3", or
// b alone. A head that is one letter is a panel's and refuses nothing.
func (l labelled) partOf(head string) bool {
	words := strings.Fields(headEnd.ReplaceAllString(head, ""))
	if len(words) == 0 {
		return true
	}
	own := bareNumber(words[len(words)-1])
	if joined := joinedHead.FindStringSubmatch(own); joined != nil {
		own = joined[1]
	}
	return utf8.RuneCountInString(own) == 1 && !strings.ContainsAny(own, digits) || strings.HasPrefix(l.number, own) ||
		!strings.ContainsAny(l.number, digits)
}

// captions are the captions of a float that print a head, not those of floats inside it.
func (n *ReferenceNames) captions(id string, float *paperdoc.Node) []string {
	var found []string
	for _, child := range float.Children {
		node := n.doc.Nodes[child]
		switch {
		case node == nil || node.Type == "figure_float" || node.Type == "table_float" || child == id:
		case node.Type == "float_caption" && node.Semantics != nil && node.Semantics.PrintedHead != nil:
			found = append(found, child)
		default:
			found = append(found, n.captions(child, node)...)
		}
	}
	return found
}

// within is whether the node id is around or one of its descendants.
func (n *ReferenceNames) within(id, around string) bool {
	parents := n.Parents()
	for seen := 0; id != "" && seen <= len(n.doc.Nodes); seen++ {
		if id == around {
			return true
		}
		id = parents[id]
	}
	return false
}

// captionWord is the word of a caption's head: Figure and Table in full, any other as printed; a head of a number alone
// takes the float's own.
func captionWord(head, float string) string {
	word := ""
	if match := headNumber.FindStringSubmatch(strings.TrimSpace(head)); match != nil {
		word = match[1]
	}
	lower := strings.ToLower(word)
	switch {
	case strings.Contains(lower, "fig"):
		return figureKind
	case strings.Contains(lower, "tab"):
		return tableKind
	case word == "" && float == "table_float":
		return tableKind
	case word == "":
		return figureKind
	}
	if word == strings.ToUpper(word) {
		first, size := utf8.DecodeRuneInString(word)
		return string(first) + strings.ToLower(word[size:])
	}
	return word
}

// heading is a heading's or a section's kind and whether the number is its own: the label was set under its counter, or
// it prints the number, or the number is one below it (a run-in heading that opens no section of its own).
func (l labelled) heading(node *paperdoc.Node) (kind string, owns bool) {
	if l.counter != "" && !slices.Contains(headingKinds, l.word) {
		return "", false
	}
	kind = l.word
	if kind == "" {
		kind = sectionKind
	}
	opens := node.Type == "heading" || runInHeading(node)
	if opens && l.counter != "" {
		return kind, true
	}
	if node.Semantics != nil && node.Semantics.PrintedNumber != nil {
		own := bareNumber(*node.Semantics.PrintedNumber)
		return kind, own != "" && (own == l.number || l.counter != "" && strings.HasPrefix(l.number, own))
	}
	words := strings.Fields(shownText(node))
	return kind, opens && l.number != "" && len(words) > 0 && bareNumber(words[0]) == l.number
}

// runInHeading is whether a paragraph opens with its section's heading.
func runInHeading(node *paperdoc.Node) bool {
	return node.Type == "paragraph" && node.Semantics != nil && node.Semantics.Kind != nil && *node.Semantics.Kind == "heading"
}

// formulaPlace stands for a formula in a block's shown text, as a word of its own.
const formulaPlace = " \ufffc "

// shownText is a block's text, each formula as formulaPlace.
func shownText(node *paperdoc.Node) string {
	var text strings.Builder
	for _, span := range node.Content {
		switch {
		case span.Type == "math":
			text.WriteString(formulaPlace)
		case span.Text != nil:
			text.WriteString(*span.Text)
		}
	}
	return text.String()
}
