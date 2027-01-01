package mathexport

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/mathml"
)

// The MathML the tagged PDF embeds in a formula (its associated file, decision 105 item 3): the model's own, except
// where a screen reader says something the page does not show. The HTML corrects the same places in its projection for
// browsers (cleanSpeech, labelsRight), whose geometry a PDF has no use for.

// Embedded is EmbeddedIn for a formula by itself.
func Embedded(source string) string { return EmbeddedIn(source, PaperLetters{}) }

// EmbeddedIn is a formula's MathML as the tagged PDF of a paper with these sets embeds it; the source itself when nothing is to correct.
func EmbeddedIn(source string, sets PaperLetters) (embedded string) {
	defer func() {
		if recover() != nil {
			embedded = source // MathML this parser does not read stays the model's
		}
	}()
	root := ParseRaw(source)
	MarkPaperLetters(root, sets)
	joined := joinStruck(root)
	joined = joinArrows(root) || joined
	nameStrikes(root, &strikeNames{})
	struck := &struckNames{}
	nameStruckLetters(root, struck)
	stripPlainMarks(root)
	marked := strings.Contains(source, fenceHeight) || strings.Contains(source, printedSpace) || strings.Contains(source, mathml.PrintedFace)
	walk(root, func(node *Node) {
		node.RemoveAttribute(fenceHeight)
		node.RemoveAttribute(printedSpace)
		node.RemoveAttribute(mathml.PrintedFace)
	})
	changed := embedNode(root) || joined || marked || struck.letters > 0
	changed = markPairs(root) || changed
	if !heardWhole(root) && !changed {
		return source
	}
	return root.String()
}

// embedNode corrects a node and all below it; it reports whether it changed anything.
func embedNode(node *Node) bool {
	changed := keepElement(node) // first: a struck part is a row of letters too
	changed = spokenWords(node) || changed
	if word, ok := styledWord(node, tokenString(node)); ok {
		setIntent(node, word) // several letters of one alphabet in an element, which MathCAT leaves unread
		node.SetText(strings.Map(plainLetter, tokenString(node)))
		changed = true
	}
	changed = plainH(node) || changed
	if node.Name == "mtable" {
		changed = embedLabels(node) || changed
		changed = unspokenLines(node) || changed
	}
	for _, child := range node.Elements() {
		changed = embedNode(child) || changed
	}
	return changed
}

// wordLength is the number of letters side by side that MathCAT joins into one word.
const wordLength = 3

// spokenWords makes three or more letters side by side something a voice can speak. MathCAT joins them into a word, and
// of a word in mathematical letters it says those letters ("𝑠𝑤𝑖𝑡𝑐, h e s" with a plain h in it), which voices pass over.
// A word of small letters is written in plain ones, which MathML Core shows italic where each is alone in its element;
// MathCAT then says "switches", or "n m k" of what is no word. Capitals and Greek letters stay, for it takes some plain
// ones for chemistry; the invisible operator between them is the one the HTML has (separateIdentifiers). A letter with
// scripts ends a word: "length sub i".
func spokenWords(row *Node) bool {
	if !slices.Contains(speechRows, row.Name) {
		return false
	}
	changed := false
	var word []*Node // the letters, and at its end the element with scripts that the last one is the base of
	var result []*Node
	end := func() {
		if len(word) >= wordLength {
			changed = true
			result = append(result, speakable(row, word)...)
		} else {
			result = append(result, word...)
		}
		word = nil
	}
	for _, child := range row.Elements() {
		if !scriptedCharacter(child) {
			end()
			result = append(result, child)
			continue
		}
		word = append(word, child)
		if !oneCharacter(child) {
			end()
		}
	}
	end()
	if changed {
		row.setElements(result)
	}
	return changed
}

// speakable is a word's letters as plain letters, or apart when they are not small letters for the most part.
func speakable(row *Node, word []*Node) []*Node {
	letters, small := make([]*Node, len(word)), 0
	latin := true
	for index, node := range word {
		letters[index] = node
		if !oneCharacter(node) {
			letters[index] = leaf(node.Elements()[0])
		}
		letter := strings.Map(plainLetter, tokenString(letters[index]))
		latin = latin && len(letter) == 1 && asciiLetter(letter[0])
		if latin && letter >= "a" {
			small++
		}
	}
	if latin && 2*small > len(word) {
		for _, letter := range letters {
			letter.SetText(strings.Map(plainLetter, tokenString(letter)))
		}
		return word
	}
	apart := word[:1:1]
	for _, node := range word[1:] {
		apart = append(apart, newToken(row, "mo", invisibleTimes), node)
	}
	return apart
}

// keepElement writes an element that is not in MathML Core as an mrow: Firefox drops it, and what is struck out with it
// ("p = + r"). The mrow of a struck part says that it is crossed out (nameStrikes); an empty one stands for the script
// that is not there and for what is not printed.
func keepElement(node *Node) bool {
	switch node.Name {
	case mathml.StrikeElement:
		node.RemoveAttribute("notation")
	case "none", "mphantom":
		node.setElements(nil)
	default:
		return false
	}
	node.Name = "mrow"
	return true
}

// equationLabel is the intent of the cell that holds a row's equation number.
const equationLabel = ":equation-label"

// tableColumns are the table attributes that name columns by their place.
var tableColumns = []string{"columnalign", "columnspacing", "columnwidth", "columnlines"}

// placedColumns is whether an attribute of a table has a value for each column: one value is for all.
func placedColumns(table *Node) bool {
	return slices.ContainsFunc(tableColumns, func(name string) bool { return len(strings.Fields(table.Get(name))) > 1 })
}

// embedLabels corrects the rows without a number of an alignment: the collector gives every row a label cell, and
// MathCAT reads an empty one as a label all the same, or the cell after it as the label ("line with label 1 over t").
// The empty cells go, and the numbers of the other rows go to the end of their rows, where the page prints them
// (labelsRight), so that a row's first cell stays in the first column with and without a number. Where that would move
// a cell out of its column the empty cell stays, as a cell that is no label.
func embedLabels(table *Node) bool {
	var empty, numbered []*Node
	keep := placedColumns(table) || !rightLabelled(table)
	for _, row := range table.Elements() {
		cells := row.Elements()
		if row.Name != "mtr" || len(cells) == 0 || cells[0].Get("intent") != equationLabel {
			continue
		}
		if strings.TrimSpace(strings.Join(textsOf(cells[0]), "")) == "" {
			empty = append(empty, row)
		} else {
			numbered = append(numbered, row)
		}
	}
	if len(empty) == 0 {
		return false
	}
	for _, row := range empty {
		cells := row.Elements()
		if keep {
			cells[0].RemoveAttribute("intent")
			continue
		}
		row.setElements(cells[1:])
	}
	for _, row := range numbered {
		if cells := row.Elements(); !keep {
			row.setElements(append(slices.Clone(cells[1:]), cells[0]))
		}
	}
	return true
}

// Numbered is a display's MathML with its equation number, for the tagged PDF: TeX sets the number of an equation beside
// the formula, so the model's MathML lacks it, where an alignment's holds a label cell in each row. The formula becomes
// the one row of such an alignment, read and embedded as any other. An alignment without any number whose last one stands
// alone on the next page takes it in its last row. The source itself for a formula that holds a label.
func Numbered(source, number string) (numbered string) {
	defer func() {
		if recover() != nil {
			numbered = source // MathML this parser does not read stays the model's
		}
	}()
	root := ParseRaw(source)
	if root.Name != "math" {
		return source
	}
	if strings.Contains(source, equationLabel) {
		if cell := unnumbered(root); cell != nil {
			cell.setElements(ParseRaw("<mtd><mtext/></mtd>").Elements())
			cell.Elements()[0].SetText(number)
			return root.String()
		}
		return source
	}
	label := ParseRaw(`<mtable><mtr><mtd intent="` + equationLabel + `"><mtext/></mtd><mtd/></mtr></mtable>`)
	cells := label.Elements()[0].Elements()
	cells[0].Elements()[0].SetText(number)
	cells[1].setElements(root.Elements())
	root.setElements([]*Node{label})
	return root.String()
}

// unnumbered is the last label cell of a formula whose label cells are all empty; nil for one with a number.
func unnumbered(root *Node) (last *Node) {
	for _, cell := range root.Descendants() {
		if cell.Get("intent") != equationLabel {
			continue
		}
		if strings.TrimSpace(strings.Join(textsOf(cell), "")) != "" {
			return nil
		}
		last = cell
	}
	return last
}
