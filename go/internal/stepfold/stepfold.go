// Package stepfold folds the long derivations of a finished web page (decision 296): of A = … ≤ … < … = B the page shows A < B, and a
// click shows every step as the author set it. It works on the page after all its checks, and the page comes back from it unchanged.
package stepfold

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/pagetree"
)

// style is how a folded derivation looks. It needs no script. The button reaches over the short form, so that a click there opens the
// steps too; not over a long one and not on a narrow screen, where the formula has to be moved.
const style = `<style data-steps>
div[data-steps] { position: relative; margin: 1em 0; }
[data-steps-gist] { box-sizing: border-box; min-height: 2.2em; padding: 0 5.5rem; overflow-x: auto; overflow-y: hidden; text-align: center; }
[data-steps-gist] math { margin: .3em 0; }
[data-steps-number] { position: absolute; right: 5.5rem; top: .5em; }
div[data-steps] > details > summary { display: table; margin: 0 0 0 auto; list-style: none; cursor: pointer; font: .78rem system-ui, sans-serif; border: 1px solid currentColor; border-radius: 1em; padding: .1em .7em; }
div[data-steps] > details > summary::-webkit-details-marker { display: none; }
div[data-steps]:has(> details[open]) > :is([data-steps-gist], [data-steps-number]), div[data-steps] > details[open] [data-steps-button="show"], div[data-steps] > details:not([open]) [data-steps-button="hide"] { display: none; }
@media (min-width: 40.01rem) {
  div[data-steps] > details:not([open]) > summary { position: absolute; right: 0; top: .6rem; }
  div[data-steps] > details[data-steps-over]:not([open]) > summary::before { content: ""; position: absolute; inset: -.6rem 0 -.6rem -60rem; }
  div[data-steps]:has(> details:not([open])) { overflow-x: clip; }
}
@media (max-width: 40rem) { [data-steps-gist] { padding: 0; } [data-steps-number] { position: static; float: right; } }
@media print {
  div[data-steps] > details > summary { display: none; }
  @supports selector(::details-content) {
    div[data-steps] > :is([data-steps-gist], [data-steps-number]) { display: none; }
    div[data-steps] > details::details-content { content-visibility: visible; display: block; }
  }
}
</style>`

// Fold gives the page with its long derivations folded, and how many there are.
func Fold(page string) (string, int, error) {
	var places [][2]insert
	for _, f := range foldable(pagetree.Parse(page)) {
		from, _, ok := extent(page, f.first)
		_, to, found := extent(page, f.last)
		if !ok || !found || to < from {
			continue
		}
		places = append(places, [2]insert{{from, f.summary}, {to, endMark}})
	}
	if len(places) == 0 {
		return page, 0, nil
	}
	head := strings.Index(page, "</head>")
	if head < 0 {
		return page, 0, errors.New("the page has no head")
	}
	slices.SortFunc(places, func(a, b [2]insert) int { return a[0].at - b[0].at })
	inserts := []insert{{head, style}}
	for _, place := range places {
		inserts = append(inserts, place[:]...)
	}
	folded, at := strings.Builder{}, 0
	for _, next := range inserts {
		if next.at < at {
			return page, 0, errors.New("two derivations overlap")
		}
		folded.WriteString(page[at:next.at] + next.text)
		at = next.at
	}
	folded.WriteString(page[at:])
	if Unfold(folded.String()) != page {
		return page, 0, errors.New("the folded page does not give the page back")
	}
	return folded.String(), len(places), nil
}

type insert struct {
	at   int
	text string
}

// endMark ends a folded derivation; the comment tells it from the end of another details element.
const endMark = `</details></div><!--steps-->`

var added = regexp.MustCompile(`(?s)<style data-steps>.*?</style>|<div data-steps="\d+">.*?</summary>|</details></div><!--steps-->`)

// Unfold takes out what Fold added.
func Unfold(page string) string { return added.ReplaceAllString(page, "") }

// fold is a derivation that can be folded: the displays it begins and ends with, by id, and what stands for it.
type fold struct{ first, last, summary string }

func foldable(root *pagetree.Node) []fold {
	var folds []fold
	root.Walk(func(parent *pagetree.Node) {
		children := elements(parent)
		for i := 0; i < len(children); i++ {
			if !display(children[i]) {
				continue
			}
			if _, aligned := children[i].Attr("data-aligned-row"); !aligned {
				if !goesOn(children[i+1:]) {
					folds = append(folds, single(children[i])...)
				}
				continue
			}
			end := i + 1
			for end < len(children) && sameAlignment(children[i], children[end]) {
				end++
			}
			folds = append(folds, aligned(children[i:end], goesOn(children[end:]))...)
			i = end - 1
		}
	})
	return folds
}

func display(n *pagetree.Node) bool {
	class, _ := n.Attr("class")
	id, _ := n.Attr("id")
	return n.Name == "div" && class == "display_math" && id != ""
}

func sameAlignment(x, y *pagetree.Node) bool {
	_, row := y.Attr("data-aligned-row")
	first, _ := x.Attr("style")
	second, _ := y.Attr("style")
	return row && display(y) && first == second
}

// goesOn reports that the next element is a display that goes on with the one before it, with another alignment.
func goesOn(next []*pagetree.Node) bool {
	for len(next) > 0 && next[0].Name == "hr" { // where a page of the PDF ends
		next = next[1:]
	}
	if len(next) == 0 || !display(next[0]) {
		return false
	}
	math := mathOf(next[0])
	if math == nil {
		return false
	}
	l := cut(inTable(tokens(math)))
	return len(l.before) == 0 && len(l.steps) > 0 || beginsWith(l.before, binary)
}

// aligned finds the derivations of an alignment, each of whose rows is a display of its own.
func aligned(displays []*pagetree.Node, goesOn bool) []fold {
	rows := make([]row, len(displays))
	for i, d := range displays {
		if math := mathOf(d); math != nil {
			rows[i].tokens = inTable(tokens(math))
		}
		rows[i].number = numberOf(d)
	}
	var folds []fold
	for _, c := range chains(rows) {
		if sign := c.gist(); sign != "" && !(goesOn && c.last == len(displays)-1) {
			folds = append(folds, fold{idOf(displays[c.first]), idOf(displays[c.last]), c.summary(sign)})
		}
	}
	return folds
}

// single finds the derivation of one display: one line, or rows that are one derivation.
func single(d *pagetree.Node) []fold {
	math := mathOf(d)
	if math == nil {
		return nil
	}
	all := tokens(math)
	rows := []row{{tokens: all}}
	if len(all) == 1 && all[0].Name == "mtable" {
		rows = nil
		for _, r := range elements(all[0]) {
			rows = append(rows, row{tokens: tokens(r)})
		}
	}
	found := chains(rows)
	if len(found) != 1 {
		return nil
	}
	found[0].number = numberOf(d)
	if sign := found[0].gist(); sign != "" {
		return []fold{{idOf(d), idOf(d), found[0].summary(sign)}}
	}
	return nil
}

// inTable is a row's tokens where the row is a table of one line.
func inTable(all []*pagetree.Node) []*pagetree.Node {
	if len(all) != 1 || all[0].Name != "mtable" || len(elements(all[0])) != 1 {
		return all
	}
	return tokens(elements(all[0])[0])
}

func idOf(n *pagetree.Node) string {
	id, _ := n.Attr("id")
	return id
}

// mathOf is the display's formula; nil when it has none or several.
func mathOf(d *pagetree.Node) *pagetree.Node {
	var found []*pagetree.Node
	d.Walk(func(n *pagetree.Node) {
		if n.Name == "math" {
			found = append(found, n)
		}
	})
	if len(found) != 1 {
		return nil
	}
	return found[0]
}

func numberOf(d *pagetree.Node) *pagetree.Node {
	for _, child := range elements(d) {
		if kind, _ := child.Attr("data-kind"); kind == "text" && plain(child) != "" {
			return child
		}
	}
	return nil
}

// longGist is how many letters and signs of a short form surely fit beside the button.
const longGist = 45

// summary is what the page shows of a folded derivation: its short form, its number and the button. The short form stands before the
// button and not in it: a screen reader says what is in a button as plain words, and leaves a formula out.
func (c *chain) summary(sign string) string {
	line := &pagetree.Node{Name: "mrow"}
	add := func(side []*pagetree.Node) {
		for _, t := range side {
			if t.Name == gap {
				t = &pagetree.Node{Name: "mspace", Attrs: []pagetree.Attribute{{Name: "width", Value: "1em"}}}
			}
			line.Children = append(line.Children, bare(t))
		}
	}
	add(c.start)
	line.Children = append(line.Children, &pagetree.Node{Name: "mo", Children: []*pagetree.Node{{Text: sign}}})
	add(c.steps[len(c.steps)-1].side)
	if !onlyReason(c.tail) {
		add(c.tail)
	}
	math := &pagetree.Node{Name: "math", Attrs: []pagetree.Attribute{{Name: "xmlns", Value: "http://www.w3.org/1998/Math/MathML"}, {Name: "display", Value: "block"}},
		Children: []*pagetree.Node{line}}
	over := ""
	if utf8.RuneCountInString(plain(math)) <= longGist {
		over = ` data-steps-over=""`
	}
	number := ""
	if c.number != nil {
		number = `<span data-steps-number>` + pagetree.HTML(&pagetree.Node{Text: plain(c.number)}) + `</span>`
	}
	return fmt.Sprintf(`<div data-steps="%d"><div data-steps-gist>%s</div>%s<details%s><summary><span data-steps-button="show">%d steps</span><span data-steps-button="hide">hide steps</span></summary>`,
		len(c.steps), pagetree.HTML(math), number, over, len(c.steps))
}

// bare is a copy of a token without what only its first place may have: ids, links, the TeX beside it.
func bare(t *pagetree.Node) *pagetree.Node {
	copied := pagetree.Clone(t)
	copied.Walk(func(n *pagetree.Node) {
		var kept []pagetree.Attribute
		for _, a := range n.Attrs {
			if a.Name != "id" && a.Name != "href" && !strings.HasPrefix(a.Name, "data-") && !strings.HasPrefix(a.Name, "aria-") {
				kept = append(kept, a)
			}
		}
		n.Attrs = kept
		var children []*pagetree.Node
		for _, child := range n.Children {
			if !strings.HasPrefix(child.Name, "annotation") {
				children = append(children, child)
			}
		}
		n.Children = children
	})
	return copied
}

// extent is where the element with an id stands in the page's source.
func extent(page, id string) (from, to int, ok bool) {
	at := strings.Index(page, ` id="`+id+`"`)
	if at < 0 {
		return 0, 0, false
	}
	from = strings.LastIndex(page[:at], "<")
	if from < 0 || !strings.HasPrefix(page[from:], "<div") {
		return 0, 0, false
	}
	depth := 0
	for to = from; ; {
		open, shut := strings.Index(page[to:], "<div"), strings.Index(page[to:], "</div>")
		if shut < 0 {
			return 0, 0, false
		}
		if open >= 0 && open < shut {
			depth++
			to += open + len("<div")
			continue
		}
		depth--
		to += shut + len("</div>")
		if depth == 0 {
			return from, to, true
		}
	}
}
