package mathexport

import (
	"slices"
	"strings"
)

// MathCAT 0.7.7, the reader of NVDA and JAWS, passes over some formulas and parts of formulas that are valid MathML and look right. These
// changes show the same and are heard. They are the last ones, so that no other step meets a row or a sign it does not expect.

// changesOfNodes are those of any element, changesOfRows those of a row alone, in this order; each reports whether it changed something.
var (
	changesOfNodes = []func(*Node) bool{
		readAsLines, strutInRow, nameValueAt, nameOrdinal, nameScriptWords, nameLowerFoot, namePerp, readsLabel, namesPower, nameLabelledBrace, boldNumber,
		partSpacedLetters, applyToArgument, applyResult, nameVariant, nameSun,
	}
	changesOfRows = []func(*Node) bool{
		operatorBetweenStates, nameEmptyNorm, typedNorms, placeholderLengths, scriptedBars, pairedBars, expectationBraces, setRows, nameLabelledFences, nameOrdinalOfBrackets, nameRanges,
		nameLabelsOfBrackets,
		namePowersOfBrackets, nameRestriction, partModulus, nameUncertainNumbers, nameNoUnit,
	}
)

// heardWhole makes them in a formula; it reports whether there were any.
func heardWhole(root *Node) bool {
	changed := false
	walk(root, func(node *Node) {
		for _, change := range changesOfNodes {
			changed = change(node) || changed
		}
		if !slices.Contains(speechRows, node.Name) {
			return
		}
		for _, change := range changesOfRows {
			changed = change(node) || changed
		}
	})
	if changed {
		breakInGroups(root)
	}
	changed = nameSigns(root) || changed
	return bracketsKeepContent(root) || changed
}

// breakInGroups marks the rows made around pieces of a broken row (breakLines) as broken rows too: a line may still end in them, and their
// signs keep the space they state for the style sheet.
func breakInGroups(row *Node) {
	broken := row.Get("class") == breaksClass
	for _, child := range row.Elements() {
		if broken && madeRow(child) && holdsBrokenPiece(child) {
			child.SetAttribute("class", breaksClass)
		}
		breakInGroups(child)
	}
}

func madeRow(node *Node) bool { return node.Name == "mrow" && !node.Has("class") }

// holdsBrokenPiece looks through the rows in the row: the braces behind an E hold one for what is between them. One of them may be marked
// already, that around all behind a space (books/0004).
func holdsBrokenPiece(row *Node) bool {
	return slices.ContainsFunc(row.Elements(), func(node *Node) bool {
		return node.Get("class") == breakClass || node.Name == "mrow" && node.Get("class") == breaksClass || strings.Contains(node.Get("style"), "--before:") || madeRow(node) && holdsBrokenPiece(node)
	})
}

// heardOnPage makes them in a formula of the page, and names the words typed as letters; the tagged PDF writes those in plain letters (spokenWords).
func heardOnPage(root *Node) {
	heardWhole(root)
	for _, row := range append([]*Node{root}, root.Descendants()...) { // listed first: a word's own row is not looked at again
		nameLetterWords(row)
	}
}

// strutInRow sets a box that holds a strut beside one element in a row of its own. MathCAT takes the strut out and puts the element in the
// place of the box, and then finds no words for the whole formula where that place is a cell of a table with an empty cell or a script.
func strutInRow(box *Node) bool {
	children := box.Elements()
	if (box.Name != "mstyle" && box.Name != "mpadded") || len(children) < 2 {
		return false
	}
	struts := 0
	for _, child := range children {
		if child.Name == "mspace" {
			struts++
		}
	}
	if struts == 0 || struts != len(children)-1 {
		return false
	}
	row := &Node{Name: "mrow", Parent: box}
	row.setElements(children)
	box.setElements([]*Node{row})
	return true
}

// bracketsKeepContent sets what stands between the brackets of a row in a table in a row of its own. Where an upright word of the formula is a
// chemical symbol (Pr, K, NP), MathCAT looks for chemistry in the cells, and then keeps only the first element between such brackets: (1 − δ)μ
// was heard as "1 mu", {a, b} as "the set a". It comes last, when the signs of the row have their names.
func bracketsKeepContent(root *Node) bool {
	changed := false
	for _, table := range withSelf(root) {
		if table.Name != "mtable" {
			continue
		}
		for _, row := range table.Descendants() {
			changed = contentInRow(row) || changed
		}
	}
	if changed {
		breakInGroups(root)
	}
	return changed
}

func contentInRow(row *Node) bool {
	if !slices.Contains(speechWrappers, row.Name) {
		return false
	}
	changed := false
	for at := 0; at < len(row.Elements()); at++ {
		children := row.Elements()
		open := bracketBefore(children, at)
		if open < 0 || at-open < 3 {
			continue
		}
		if inside := children[open+1 : at]; standsAlone(inside) && fixedInside(inside) {
			wrap(row, inside[0], inside[len(inside)-1])
			at, changed = open+2, true
		}
	}
	return changed
}

// bracketBefore is the place of the bracket that the closing one at the place closes, with a script or without; -1 when there is none.
func bracketBefore(children []*Node, at int) int {
	shut := signOf(scriptCore(children[at]))
	if !among(shut, ")]}") || children[at].Name != "mo" && !slices.Contains([]string{"msub", "msup", "msubsup"}, children[at].Name) {
		return -1
	}
	depth := 1
	for open := at - 1; open >= 0; open-- {
		if depth -= bracketStep(children[open]); depth == 0 {
			if speechPairs[signOf(children[open])] == shut {
				return open
			}
			return -1
		}
	}
	return -1
}

// boldNumber names a number of a mathematical alphabet that MathCAT leaves unread: one of several digits (𝟏𝟑), and one digit before the full
// stop, which it joins to a number it does not know (𝟎.).
func boldNumber(node *Node) bool {
	text := tokenString(node)
	if node.Name != "mn" || node.Has("intent") || len([]rune(text)) < 2 && signOf(beside(node, 1)) != "." {
		return false
	}
	plain := strings.Map(plainDigit, text)
	if plain == text || strings.Trim(plain, "0123456789.") != "" || strings.Count(plain, ".") > 1 || strings.HasPrefix(plain, ".") || strings.HasSuffix(plain, ".") {
		return false
	}
	if strings.Trim(text, "𝟎𝟏𝟐𝟑𝟒𝟓𝟔𝟕𝟖𝟗") == "" {
		plain = "bold-" + plain
	}
	node.SetAttribute("intent", plain)
	return true
}

// plainDigit is a digit of the mathematical alphabets (U+1D7CE–U+1D7FF, five times 0 to 9) as a plain one.
func plainDigit(character rune) rune {
	if character >= 0x1D7CE && character <= 0x1D7FF {
		return '0' + (character-0x1D7CE)%10
	}
	return character
}

// partModulus puts U+2063 INVISIBLE SEPARATOR before (mod k) and between a closing bracket and a restriction: MathCAT hears a factor there,
// "0 times, open paren mod k" and "close paren; times, restricted to".
func partModulus(row *Node) bool {
	children := row.Elements()
	result := make([]*Node, 0, len(children))
	for index, child := range children {
		if index > 0 && (isModulus(child) || restrictsBracket(children[index-1], child)) && signOf(children[index-1]) != invisibleSeparator {
			result = append(result, newToken(row, "mo", invisibleSeparator))
		}
		result = append(result, child)
	}
	if len(result) == len(children) {
		return false
	}
	row.setElements(result)
	return true
}

// restrictsBracket tells that a restriction stands behind a closing bracket.
func restrictsBracket(before, node *Node) bool {
	if node.Get("intent") != restrictedName {
		return false
	}
	parts := flatParts(before)
	return len(parts) > 0 && bracketStep(parts[len(parts)-1]) < 0
}

// isModulus tells that a row is a bracket around the word mod and something behind it.
func isModulus(node *Node) bool {
	parts := node.Elements()
	return node.Name == "mrow" && len(parts) > 3 && signOf(parts[0]) == "(" && plainText(parts[1]) == "mod"
}

// partSpacedLetters puts U+2062 after a letter that a thin space parts from the next one (𝑢 d𝑢, d𝑞 d𝜈): MathCAT does not see the space and
// joins them into a word it cannot speak. Letters side by side have the sign already (separateIdentifiers).
// Only in a row: in an element with a fixed number of parts (msubsup) another one would break it.
func partSpacedLetters(row *Node) bool {
	if !slices.Contains(speechRows, row.Name) {
		return false
	}
	children := row.Elements()
	result := make([]*Node, 0, len(children))
	for index, child := range children {
		result = append(result, child)
		if index+2 < len(children) && oneCharacter(child) && !differential(child) && !child.Has("intent") &&
			wordSpace(children[index+1]) && scriptedCharacter(children[index+2]) {
			result = append(result, newToken(row, "mo", invisibleTimes))
		}
	}
	if len(result) == len(children) {
		return false
	}
	row.setElements(result)
	return true
}
