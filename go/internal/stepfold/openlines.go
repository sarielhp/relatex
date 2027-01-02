package stepfold

import (
	_ "embed"
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/pagetree"
)

// OpenScript opens the formulas of a page that Open prepared; the page loads it by this name.
const OpenScript = "formulas.js"

// OpenScriptText is the script itself.
//
//go:embed formulas.js
var OpenScriptText []byte

//go:embed formulas.css
var openStyle string

const (
	// longInText is how many signs a formula in the text has before it gets a button.
	longInText = 25
	// longLine and longNarrowLine are how long a line grows before it may also break at a plus or minus: in the text, and in a
	// display that does not fit the window.
	longLine, longNarrowLine = 26, 16
	// shortRest is a last summand too short for a line of its own.
	shortRest = 6
	// wideStart and wideNarrowStart are left sides that stand on a line of their own, the steps indented below.
	wideStart, wideNarrowStart = 22, 7
)

// Open prepares the formulas of a page (decision 297): a long one in the text gets a button that shows it on lines of its own, one
// for each step; a display gets its steps too, for the script to show when it does not fit the window. It gives the page and how many
// formulas it prepared. The page comes back from it unchanged (Close).
func Open(page string) (string, int, error) {
	var inserts []insert
	behind := 0 // the formulas come in the order of the page
	for _, f := range openable(pagetree.Parse(page)) {
		if at, ok := endOfMath(page[behind:], f.id); ok {
			behind += at
			inserts = append(inserts, insert{behind, f.text})
		}
	}
	if len(inserts) == 0 {
		return page, 0, nil
	}
	head := strings.Index(page, "</head>")
	if head < 0 {
		return page, 0, errors.New("the page has no head")
	}
	count := len(inserts)
	inserts = append(inserts, insert{head, "<style data-lines>\n" + openStyle + `</style><script data-lines src="` + OpenScript + `" defer="defer"></script>`})
	slices.SortFunc(inserts, func(a, b insert) int { return a.at - b.at })
	opened, at := strings.Builder{}, 0
	for _, next := range inserts {
		opened.WriteString(page[at:next.at] + next.text)
		at = next.at
	}
	opened.WriteString(page[at:])
	if Close(opened.String()) != page {
		return page, 0, errors.New("the page with the formulas' lines does not give the page back")
	}
	return opened.String(), count, nil
}

var openAdded = regexp.MustCompile(`(?s)<style data-lines>.*?</style><script data-lines .*?</script>|<button type="button" data-lines-button.*?</button>|<span data-lines=.*?</span><!--lines-->`)

// Close takes out what Open added.
func Close(page string) string { return openAdded.ReplaceAllString(page, "") }

// endOfMath is the place behind the formula with an id.
func endOfMath(page, id string) (int, bool) {
	for _, quote := range []string{`"`, `'`} {
		at := strings.Index(page, " id="+quote+id+quote)
		if at < 0 {
			continue
		}
		end := strings.Index(page[at:], "</math>")
		return at + end + len("</math>"), end >= 0 && !strings.Contains(page[at:at+end], "<math")
	}
	return 0, false
}

// opened is what stands behind the formula with an id.
type opened struct{ id, text string }

// closed are the elements whose formulas stay as they are: a button has no place in a link or a heading.
var closed = []string{"a", "button", "summary", "nav", "h1", "h2", "h3", "h4", "h5", "h6", "caption", "figcaption", "th", "svg"}

func openable(root *pagetree.Node) []opened {
	var all []opened
	var visit func(n *pagetree.Node, inDisplay bool)
	visit = func(n *pagetree.Node, inDisplay bool) {
		if slices.Contains(closed, n.Name) || display(n) && mathOf(n) == nil { // several formulas in one display stay
			return
		}
		if n.Name == "math" {
			if text := linesFor(n, inDisplay); text != "" {
				all = append(all, opened{idOf(n), text})
			}
			return
		}
		for _, child := range n.Children {
			visit(child, inDisplay || display(n))
		}
	}
	visit(root, false)
	return all
}

// linesFor is the button and the lines of a formula in the text, or the lines of a display; empty for one that stays as it is.
func linesFor(math *pagetree.Node, inDisplay bool) string {
	if idOf(math) == "" || size([]*pagetree.Node{math}) <= longInText || linked(math) {
		return ""
	}
	most, ownLine := longLine, wideStart
	if inDisplay {
		most, ownLine = longNarrowLine, wideNarrowStart
	}
	l := split(math, most)
	if l.signs() <= longInText || inDisplay && !l.narrower(ownLine) || !l.holds(math) {
		return ""
	}
	lines := l.html(ownLine)
	if inDisplay {
		return `<span data-lines="display" hidden="">` + lines + `</span><!--lines-->`
	}
	return `<button type="button" data-lines-button="" aria-expanded="false" aria-label="show formula on its own line"></button><span data-lines="text" hidden="">` +
		lines + `</span><!--lines-->`
}

// linked reports a formula that holds a link, which its copy could not keep.
func linked(math *pagetree.Node) bool {
	found := false
	math.Walk(func(n *pagetree.Node) {
		_, link := n.Attr("href")
		found = found || link || n.Name == "a"
	})
	return found
}

// lines is a formula cut for reading. What a wide space or a word like "where" sets apart is a part of its own, which goes on
// nothing above it.
type lines struct {
	parts []linePart
	label *pagetree.Node // the equation number, when it is in the formula
}

// linePart is one formula, or words with what they say: what stands before the first relation, and the steps, each from its relation
// on. A step that is still long goes on in the next one, which then begins with a plus or minus.
type linePart struct {
	start []*pagetree.Node
	steps [][]*pagetree.Node
	most  int // the length from which a line may break at a plus or minus
}

func split(math *pagetree.Node, most int) lines {
	top, label := topLevel(math)
	l := lines{label: label}
	for i, part := range apart(top) {
		if i > 0 && linking(part[0]) { // a condition is read in one
			l.parts = append(l.parts, linePart{steps: [][]*pagetree.Node{part}})
			continue
		}
		l.parts = append(l.parts, cutLines(part, most))
	}
	return l
}

// topLevel is the formula's parts, its spaces kept, and the equation number. The cells of an alignment's row follow each other; one
// that does not go on with a relation or an operator is set apart.
func topLevel(math *pagetree.Node) (top []*pagetree.Node, label *pagetree.Node) {
	top = flat(math)
	if len(top) != 1 || top[0].Name != "mtable" || len(elements(top[0])) != 1 {
		return top, nil
	}
	row := elements(top[0])[0]
	top = nil
	for _, cell := range elements(row) {
		if intent, _ := cell.Attr("intent"); intent == ":equation-label" {
			label = cell
			continue
		}
		var inCell []*pagetree.Node
		for _, child := range elements(cell) {
			inCell = append(inCell, flat(child)...)
		}
		first, last := firstInk(inCell), firstInk(reversed(top))
		if first != nil && last != nil && !goesOnWith(first) && !goesOnWith(last) {
			top = append(top, &pagetree.Node{Name: "mspace", Attrs: []pagetree.Attribute{{Name: "width", Value: "2em"}}})
		}
		top = append(top, inCell...)
	}
	return top, label
}

// goesOnWith reports a sign that joins what stands before and behind it.
func goesOnWith(t *pagetree.Node) bool { return breaks(t) || operatorIn(t, binary+":") }

func reversed(all []*pagetree.Node) []*pagetree.Node {
	back := slices.Clone(all)
	slices.Reverse(back)
	return back
}

// firstInk is the first token that is no space.
func firstInk(all []*pagetree.Node) *pagetree.Node {
	for _, t := range all {
		if plain(t) != "" {
			return t
		}
	}
	return nil
}

// wideSpace is the space, in em, that sets a second formula or a condition apart; TeX's spaces in a formula are smaller.
const wideSpace = 0.9

// apart cuts the top level at wide spaces, behind a semicolon and before words like "where" and "since"; not in brackets, nor before a
// relation, which goes on with what stands before the space.
func apart(top []*pagetree.Node) [][]*pagetree.Node {
	var all [][]*pagetree.Node
	var part []*pagetree.Node
	closes, width := enclosed(top), 0.0
	for i, t := range top {
		if plain(t) == "" {
			width += spaceOf(t)
			part = append(part, t)
			continue
		}
		last := firstInk(reversed(part))
		if !closes[i] && last != nil && (width >= wideSpace && !goesOnWith(t) || operatorIn(last, ";") || linking(t)) {
			all, part = append(all, part), nil
		}
		part, width = append(part, t), 0
	}
	if len(part) > 0 {
		all = append(all, part)
	}
	return all
}

// spaceOf is the width of a token without signs.
func spaceOf(t *pagetree.Node) float64 {
	width := 0.0
	for _, p := range parts(t) {
		width += p.space
	}
	return width
}

// linking reports a word that begins a condition, a reason or a second formula. A name like "opt" is none.
func linking(t *pagetree.Node) bool {
	if t = base(t); t.Name != "mtext" && t.Name != "mi" && t.Name != "mo" {
		return false
	}
	text := strings.ToLower(plain(t))
	return linkWord.MatchString(text) || reason.MatchString(text)
}

// enclosed says of each token whether it stands inside brackets, or bars, that are parts of the top level of their own.
func enclosed(top []*pagetree.Node) []bool {
	inside, depth, bar := make([]bool, len(top)), 0, ""
	for i, t := range top {
		sign := plain(base(t))
		if bar != "" && sign == bar && operatorIn(base(t), pairedBars) {
			bar = ""
			inside[i] = true
			continue
		}
		inside[i] = depth > 0 || bar != ""
		depth = max(0, depth+nesting(t))
		if bar == "" && t.Name == "mo" && operatorIn(t, pairedBars) && closesLater(top[i+1:], sign) {
			bar = sign
		}
	}
	return inside
}

// pairedBars stand around a value; ∣ and ∥ are relations.
const pairedBars = "|‖"

// closesLater finds the bar that closes one.
func closesLater(rest []*pagetree.Node, bar string) bool {
	return slices.ContainsFunc(rest, func(t *pagetree.Node) bool { return base(t).Name == "mo" && plain(base(t)) == bar })
}

func cutLines(top []*pagetree.Node, most int) linePart {
	l, inside := linePart{most: most}, enclosed(top)
	if !hasBreak(top, inside) {
		l.steps = [][]*pagetree.Node{nil} // no relation: the whole is one line, or breaks at plus and minus
	}
	for i, t := range top {
		last := len(l.steps) - 1
		switch {
		case !inside[i] && breaks(t) && (last < 0 || size(l.steps[last]) > 0):
			l.steps = append(l.steps, append(l.takeColon(), t))
		case !inside[i] && last >= 0 && operatorIn(t, summand) && size(l.steps[last]) > most:
			l.steps = append(l.steps, []*pagetree.Node{t})
		case last < 0:
			l.start = append(l.start, t)
		default:
			l.steps[last] = append(l.steps[last], t)
		}
	}
	l.joinShort()
	return l
}

// startLines are the lines of a start that stands by itself: a long one breaks at a plus or minus.
func (l *linePart) startLines() [][]*pagetree.Node {
	return cutLines(l.start, l.most).steps
}

func hasBreak(top []*pagetree.Node, inside []bool) bool {
	for i, t := range top {
		if !inside[i] && breaks(t) {
			return true
		}
	}
	return false
}

// takeColon takes a colon from the end of the line above: := may be two signs.
func (l *linePart) takeColon() []*pagetree.Node {
	line := &l.start
	if len(l.steps) > 0 {
		line = &l.steps[len(l.steps)-1]
	}
	for i, t := range slices.Backward(*line) {
		if operatorIn(t, ":") {
			colon := slices.Clone((*line)[i:])
			*line = (*line)[:i]
			return colon
		}
		if plain(t) != "" {
			return nil
		}
	}
	return nil
}

const summand = "+−-±∓"

// joinShort gives a short last summand back to the line above it.
func (l *linePart) joinShort() {
	for i := len(l.steps) - 1; i > 0; i-- {
		if operatorIn(l.steps[i][0], summand) && size(l.steps[i]) <= shortRest {
			l.steps[i-1] = append(l.steps[i-1], l.steps[i]...)
			l.steps = slices.Delete(l.steps, i, i+1)
		}
	}
}

// breaks reports a sign a line can begin with. Unlike a fold it claims nothing, so arrows and ≠ serve too; not ↦, before which a
// new variable often stands: X → Y, x ↦ f(x).
func breaks(t *pagetree.Node) bool {
	return signOf(t) != "" || operatorIn(base(t), "→⟶↔⟷⇄≠")
}

// flat are the parts of a formula on its top level, its spaces kept.
func flat(n *pagetree.Node) []*pagetree.Node {
	children := elements(n)
	switch n.Name {
	case "annotation", "annotation-xml", "maligngroup", "malignmark":
		return nil
	case "mrow":
		if len(children) == 1 && signOf(n) != "" || fenced(children) {
			return []*pagetree.Node{n}
		}
	case "math", "semantics", "mstyle", "mpadded":
	default:
		return []*pagetree.Node{n}
	}
	var all []*pagetree.Node
	for _, child := range children {
		all = append(all, flat(child)...)
	}
	return all
}

func size(side []*pagetree.Node) int {
	return utf8.RuneCountInString(strings.ReplaceAll(words(side), " ", ""))
}

// tokens are all parts of the lines, in their order.
func (l *lines) tokens() []*pagetree.Node {
	var all []*pagetree.Node
	for _, part := range l.parts {
		all = append(all, part.start...)
		for _, step := range part.steps {
			all = append(all, step...)
		}
	}
	return all
}

func (l *lines) signs() int { return size(l.tokens()) }

// narrower reports that the lines take less room than the formula in one line.
func (l *lines) narrower(ownLine int) bool {
	return len(l.parts) > 1 || len(l.parts) == 1 && (len(l.parts[0].steps) > 1 || size(l.parts[0].start) > ownLine)
}

// holds reports that the lines say all the formula says, in its order.
func (l *lines) holds(math *pagetree.Node) bool {
	want := plain(math)
	if l.label != nil {
		want = strings.Replace(want, plain(l.label), "", 1)
	}
	squeeze := strings.NewReplacer(" ", "", "\n", "")
	return squeeze.Replace(words(l.tokens())) == squeeze.Replace(want)
}

func (l *lines) html(ownLine int) string {
	var page strings.Builder
	if l.label != nil {
		page.WriteString(`<span data-lines-number>` + pagetree.HTML(&pagetree.Node{Text: plain(l.label)}) + `</span>`)
	}
	for _, part := range l.parts {
		page.WriteString(part.html(ownLine))
	}
	return page.String()
}

// html is a part as a formula: the start at the right of a first column, the steps below each other in the second. Where the start
// is empty, or wider than ownLine and so on a line of its own, there is one column: a screen reader would name an empty one.
func (l *linePart) html(ownLine int) string {
	var page strings.Builder
	alone := size(l.start) > ownLine
	beside := size(l.start) > 0 && !alone
	columns := "left"
	if beside {
		columns = "right left"
	}
	page.WriteString(`<math xmlns="http://www.w3.org/1998/Math/MathML" display="block"><mtable displaystyle="true" columnalign="` + columns + `">`)
	if alone {
		for i, line := range l.startLines() {
			page.WriteString(`<mtr><mtd data-lines-step="">`)
			if i > 0 {
				page.WriteString(`<mspace width="0.8em"></mspace>`)
			}
			page.WriteString(cell(line) + `</mtd></mtr>`)
		}
	}
	for i, step := range l.steps {
		page.WriteString(`<mtr>`)
		if beside {
			start := ""
			if i == 0 {
				start = cell(l.start)
			}
			page.WriteString(`<mtd data-lines-left="">` + start + `</mtd>`)
		}
		page.WriteString(`<mtd data-lines-step="">`)
		if alone {
			page.WriteString(`<mspace width="1.4em"></mspace>`)
		}
		if i > 0 && operatorIn(step[0], summand) {
			page.WriteString(`<mspace width="1.6em"></mspace>`)
		}
		page.WriteString(cell(step) + `</mtd></mtr>`)
	}
	return page.String() + `</mtable></math>`
}

func cell(side []*pagetree.Node) string {
	var page strings.Builder
	for _, t := range side {
		page.WriteString(pagetree.HTML(bare(t)))
	}
	return page.String()
}
