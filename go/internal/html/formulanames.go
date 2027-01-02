package html

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/pagetree"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A heading or a run-in title that holds words and formulas is named with its formulas, "6.1 h right arrow c decays". A browser's own name leaves them out: lists of headings showed "6.1 decays", and Orca, which says the name of an element whose
// lines are single words, said so too (papers6/0788, 139 headings of 160 papers hold a formula). A name in English says the formulas in
// words, as a table's head does (decision 095); in other languages, and where a formula has no words, it is their linear form. An entry of
// a printed contents list is a link, whose name must hold the words it shows (WCAG 2.5.3, axe's label-content-name-mismatch): its formulas are
// named within it (formulasInWords).

// titleName is formulaName for a heading that has no name of another kind.
func (p *Paper) titleName(tag, name, content string, node *paperdoc.Node) string {
	if tag[0] != 'h' || strings.Contains(name, " aria-") {
		return ""
	}
	return p.formulaName(content, node.Content)
}

// formulaName is the attribute that names an element with this content; "" without a formula, or without words beside it.
func (p *Paper) formulaName(content string, spans []*paperdoc.Span) string {
	if !strings.Contains(content, "<math") {
		return ""
	}
	tree, english, words := pagetree.Parse(content), p.headerEnglish(spans), false
	dropOrnaments(tree, new(string))
	tree.Walk(func(node *pagetree.Node) {
		node.Children = slices.DeleteFunc(node.Children, passedOver)
		if node.Name == "math" {
			p.wordFormula(node, english)
		}
	})
	tree.Walk(func(node *pagetree.Node) {
		words = words || node.Name != "math" && slices.ContainsFunc(node.Children, func(child *pagetree.Node) bool {
			return child.Name == "" && strings.TrimSpace(child.Text) != ""
		})
	})
	if !words {
		return ""
	}
	return ` aria-label="` + htmlkit.Escape(paperdoc.HeadingAloud(apartFromWords(tree.HeadingText()))) + `"`
}

// dropOrnaments takes the formulas that are the ornament behind a heading's number out of it; before is the text read so far.
func dropOrnaments(node *pagetree.Node, before *string) {
	node.Children = slices.DeleteFunc(node.Children, func(child *pagetree.Node) bool {
		switch child.Name {
		case "":
			*before += child.Text
		case "math":
			if text := child.HeadingText(); !paperdoc.IsOrnament(*before, text) {
				*before += text
				return false
			}
			return true
		default:
			dropOrnaments(child, before)
		}
		return false
	})
}

// formulasInWords are the contents of a link in which every formula says its words, clipped beside it as a tag set in math does (formulaLink):
// the browser's own name of the link left it out, "13.5.3 Computing an -net" (books/0008).
func (p *Paper) formulasInWords(content string, spans []*paperdoc.Span) string {
	if !strings.Contains(content, "<math") {
		return content
	}
	english := p.headerEnglish(spans)
	return mathElementBlock.ReplaceAllStringFunc(content, func(math string) string {
		id := mathIdentifier.FindStringSubmatch(mathOpenTag.FindString(math))
		if id == nil || p.doc.Nodes[id[1]] == nil {
			return math
		}
		name := apartFromWords(p.formulaWords(p.doc.Nodes[id[1]], english))
		return `<span aria-hidden="true">` + math + `</span><span data-link-name style="` + clippedStyle + `">` + htmlkit.Escape(name) + `</span>`
	})
}

var mathIdentifier = regexp.MustCompile(` id=["']([^"']+)["']`)

// apartFromWords is a name whose formulas stand between nameStart and nameEnd, each apart from a letter or digit beside it.
func apartFromWords(name string) string {
	name = invisibleOperators.Replace(name)
	name = wordBeforeName.ReplaceAllString(nameBeforeWord.ReplaceAllString(name, " $1"), "$1 ")
	name = strings.NewReplacer(nameStart, "", nameEnd, "").Replace(name)
	return strings.Join(strings.Fields(name), " ")
}

// nameStart and nameEnd stand around a formula's words until it is known what is printed beside them: a letter, a digit or another formula
// is kept apart from them, as in a table's head (formulaSpaces).
const nameStart, nameEnd = "\uE000", "\uE001"

var (
	wordBeforeName = regexp.MustCompile(`([\pL\p{Nd}])` + nameStart)
	nameBeforeWord = regexp.MustCompile(nameEnd + `(` + nameStart + `|[\pL\p{Nd}])`)
)

// passedOver is whether a name leaves the piece out: what is hidden from screen readers, and the call of a note.
func passedOver(node *pagetree.Node) bool {
	hidden, _ := node.Attr("aria-hidden")
	kind, _ := node.Attr("data-kind")
	return hidden == "true" || kind == "note_reference"
}

// wordFormula makes the formula's words, or else its linear form, all that it holds.
func (p *Paper) wordFormula(math *pagetree.Node, english bool) {
	id, _ := math.Attr("id")
	if node := p.doc.Nodes[id]; node != nil && node.MathML != nil {
		math.Attrs, math.Children = nil, []*pagetree.Node{{Text: p.formulaWords(node, english)}}
	}
}

// formulaWords are the formula's words, in English or where it has none its linear form, between nameStart and nameEnd (apartFromWords).
func (p *Paper) formulaWords(node *paperdoc.Node, english bool) string {
	if node == nil || node.MathML == nil {
		return ""
	}
	name := ""
	if english {
		name, _ = mathexport.SpokenName(mathexport.ParsePaper(*node.MathML), mathexport.AuthorTeX(node.Map()), p.macros, p.meanings, p.sets)
	}
	if name == "" {
		name = p.captionMathName(node)
	}
	return nameStart + name + nameEnd
}

// namedTitle is a paragraph's content with its run-in title named by formulaName.
func (p *Paper) namedTitle(title runinTitle, html string, content []*paperdoc.Span) string {
	open := title.edge(0)
	at := strings.Index(html, open)
	if open == "" || at < 0 {
		return html
	}
	inner := html[at+len(open):]
	inner = inner[:spanEnd(inner)]
	return html[:at] + strings.TrimSuffix(open, ">") + p.formulaName(inner, content[:min(title.spans, len(content))]) + ">" + html[at+len(open):]
}

// spanEnd is where the span that the text stands in ends.
func spanEnd(html string) int {
	depth := 0
	for at := 0; ; {
		next := strings.Index(html[at:], "span")
		if next < 0 {
			return len(html)
		}
		at += next
		switch {
		case strings.HasSuffix(html[:at], "</"):
			if depth == 0 {
				return at - len("</")
			}
			depth--
		case strings.HasSuffix(html[:at], "<"):
			depth++
		}
		at += len("span")
	}
}
