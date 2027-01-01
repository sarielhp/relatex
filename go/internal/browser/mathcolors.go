package browser

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// colorRun is a run of a formula's printed characters in one colour: how many, and the last of them.
type colorRun struct {
	color string
	count int
	last  rune
}

// formulaRuns are the runs of a formula: first those of all but its equation numbers, then those of each printed number,
// from top to bottom. The document writes a row's number first and the page may show it last, so a number is read on
// its own.
type formulaRuns [][]colorRun

// add counts text in its colour in one of the lists.
func (f formulaRuns) add(list int, color, text string) {
	f[list] = addRun(f[list], color, text)
}

// numbered returns the runs with a list for the number cell that starts here, and the list its text goes to.
func (f formulaRuns) numbered(name, intent string, list int) (formulaRuns, int) {
	if name != "mtd" || intent != ":equation-label" {
		return f, list
	}
	return append(f, nil), len(f)
}

// recordedRuns are the colours of a formula's printed characters in reading order, read from the document alone: its
// plain MathML and the paths of math_colors, without the page's projection. An ink the page does not show is
// black, but in a cell on a ground of its own every ink is shown.
func recordedRuns(node map[string]any, hidden map[string]bool) formulaRuns {
	colors := map[string]string{}
	recorded := paperdoc.NodeFromMap(node)
	for _, ink := range recorded.MathColors {
		colors[ink.Path] = ink.Color
	}
	onGround := func(path string) bool {
		return slices.ContainsFunc(recorded.MathGrounds, func(ground mathml.Ink) bool { return strings.HasPrefix(path+"/", ground.Path+"/") })
	}
	runs := formulaRuns{nil}
	var walk func(element *mathml.Node, path, color string, list int)
	walk = func(element *mathml.Node, path, color string, list int) {
		runs, list = runs.numbered(element.Name, element.Attr("intent"), list)
		if own, ok := colors[path]; ok {
			color = own
		}
		shown := color
		if hidden[color] && !onGround(path) {
			shown = mathml.InkBlack
		}
		seen := map[string]int{}
		for _, child := range element.Children {
			if child.Name == "" {
				runs.add(list, shown, child.Text)
				continue
			}
			seen[child.Name]++
			walk(child, path+"/"+child.Name+"["+strconv.Itoa(seen[child.Name])+"]", color, list)
		}
	}
	walk(mathml.ParsePaper(fetchString(node, "mathml")), "/math", mathml.InkBlack, 0)
	return runs.withoutEmpty()
}

// withoutEmpty drops the numbers that print nothing: an unnumbered row of an alignment has an empty number cell.
func (f formulaRuns) withoutEmpty() formulaRuns {
	return append(f[:1:1], slices.DeleteFunc(slices.Clone(f[1:]), func(number []colorRun) bool { return len(number) == 0 })...)
}

// equal: the same colours for the same counts of characters, in the formula and in each number.
func (f formulaRuns) equal(other formulaRuns) bool {
	same := func(a, b colorRun) bool { return a.color == b.color && a.count == b.count }
	return slices.EqualFunc(f, other, func(a, b []colorRun) bool { return slices.EqualFunc(a, b, same) })
}

// shownRuns are the same runs over a formula of the page's inventory, in the colours the browser computed.
func shownRuns(tree map[string]any) formulaRuns {
	return readShown(tree, mathml.InkBlack, formulaRuns{nil}, 0).withoutEmpty()
}

func readShown(tree map[string]any, color string, runs formulaRuns, list int) formulaRuns {
	if tree["tag"] == "annotation" {
		return runs
	}
	if tree["tag"] == "mtd" {
		intent, _ := asMap(tree["attributes"])["intent"].(string)
		runs, list = runs.numbered("mtd", intent, list)
	}
	if own, ok := tree["color"].(string); ok {
		color = own
	}
	children, _ := tree["children"].([]any)
	for _, child := range children {
		if text, ok := child.(string); ok {
			runs.add(list, color, text)
			continue
		}
		runs = readShown(asMap(child), color, runs, list)
	}
	return runs
}

func addRun(runs []colorRun, color, text string) []colorRun {
	for _, sign := range strings.Map(printed, stackedDots.Replace(text)) {
		last := len(runs) - 1
		if last < 0 || runs[last].color != color {
			runs = append(runs, colorRun{color, 1, sign})
			continue
		}
		if !oneArrow(runs[last].last, sign) {
			runs[last].count++
		}
		runs[last].last = sign
	}
	return runs
}

// stackedDots counts a sign of three dots as the three: TeX stacks full points for \vdots and \ddots, and the page has one sign for them
// (mathexport's setDots).
var stackedDots = strings.NewReplacer("⋮", "...", "⋱", "...")

// oneArrow tells that two signs are parts of one arrow: TeX sets \longrightarrow and \xrightarrow of a shaft and a head, "−→", and the page has
// one sign for them (mathexport's joinArrows).
func oneArrow(before, sign rune) bool {
	const left, shaft, right = "←⇐", "−=", "→⇒"
	return strings.ContainsRune(shaft, before) && strings.ContainsRune(right, sign) ||
		strings.ContainsRune(left, before) && strings.ContainsRune(shaft+right, sign)
}

// printed drops the characters that print nothing: spaces, function application, invisible times, separator and plus.
func printed(r rune) rune {
	if unicode.IsSpace(r) || r >= 0x2061 && r <= 0x2064 || r == 0xFEFF {
		return -1
	}
	return r
}

// verifyMathColors requires each coloured formula of the page to print its characters in the recorded colours, in order.
func verifyMathColors(observed []any, recorded []formulaRuns) {
	for index, runs := range recorded {
		if runs == nil {
			continue
		}
		if shown := shownRuns(asMap(asMap(observed[index])["tree"])); !shown.equal(runs) {
			fail("Browser shows formula %d in other colours than the document records: %v for %v", index, shown, runs)
		}
	}
}
