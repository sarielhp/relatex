package mathexport

import (
	"regexp"
	"slices"
)

// linesIntent has MathCAT read a table as the lines of a formula, "2 lines; line 1; ...", and not by rows and columns.
const linesIntent = ":system-of-equations"

// lineTables are the classes of the tables of displays, which no array has; alignedColumns the columns of an alignment (align, split, aligned)
// or of a stack of lines (\substack); lineSigns the signs at which the columns of an alignment meet, + and − aside, which can begin a number.
const lineSigns = "=≠<>≤≥⩽⩾≦≧≪≫≲≳∼≃≅≈≡∝≜≐≔:→⟶↦⟼←⇒⟹⇔⟺∈∉∋⊂⊆⊊⊃⊇≺≻⪯⪰⊢⊨×⋅∘∧∨∪∩⊕⊗"

var (
	lineTables     = []string{"align", "eqnarray", "gather", "multline"}
	alignedColumns = regexp.MustCompile(`^(right|left|center|(right left)( right left)*)$`)
)

// readAsLines names the lines of a formula set as a table. MathCAT knows them by themselves only where a cell begins or ends with an equals
// sign, and says else "array of; row 1; column 1; empty, column 2; is less than or equal to" (decision 215, amendment 2026-12-27). A table in
// brackets is a matrix, a vector or a list of cases, and one whose columns do not meet at a sign holds values: they stay, and so do two
// equations beside each other, which would run together.
func readAsLines(table *Node) bool {
	if table.Name != "mtable" || table.Has("intent") {
		return false
	}
	class := table.Get("class")
	if !slices.Contains(lineTables, class) && (!alignedColumns.MatchString(table.Get("columnalign")) || inBrackets(table) || !rowsMeet(table)) {
		return false
	}
	if (class == "align" || class == "") && slices.ContainsFunc(cellsOf(table), severalEquations) {
		return false
	}
	table.SetAttribute("intent", linesIntent)
	return true
}

// inBrackets tells that a sign that brackets stands beside the table or beside the table whose cell it fills.
func inBrackets(table *Node) bool {
	for node := table; ; {
		for node.Parent != nil && slices.Contains(speechScripts, node.Parent.Name) && node.Parent.Elements()[0] == node {
			node = node.Parent
		}
		if slices.ContainsFunc([]int{-1, 1}, func(step int) bool {
			return among(signOf(scriptCore(beside(node, step))), "()[]{}|‖⟨⟩⌈⌉⌊⌋")
		}) {
			return true
		}
		for node = node.Parent; node != nil && slices.Contains(speechWrappers, node.Name); {
			node = node.Parent
		}
		if node == nil || node.Name != "mtd" || node.Parent == nil || node.Parent.Parent == nil {
			return false
		}
		node = node.Parent.Parent
	}
}

// cellsOf are the cells of each row, the one of the equation number aside.
func cellsOf(table *Node) [][]*Node {
	rows := [][]*Node{}
	for _, row := range table.Elements() {
		rows = append(rows, slices.DeleteFunc(slices.Clone(row.Elements()), func(cell *Node) bool { return cell.Get("intent") == ":equation-label" }))
	}
	return rows
}

// severalEquations tells that a row holds a second equation, in the third cell or a later one of its pairs; words there are a remark.
func severalEquations(cells []*Node) bool {
	for at := 2; at < len(cells); at += 2 {
		if first := edgeOf(cells[at], 1); first != nil && first.Name != "mtext" {
			return true
		}
	}
	return false
}

// rowsMeet tells that in every row the first two cells are one formula: one of them is empty or has words at the place where they meet, or a
// sign of lineSigns stands there. Columns without a gap (aligned, split) are printed as one formula wherever they meet, but for a + or − that
// begins the second, which can be the sign of a number.
func rowsMeet(table *Node) bool {
	gapless := zeroLength.MatchString(table.Get("columnspacing"))
	return !slices.ContainsFunc(cellsOf(table), func(cells []*Node) bool {
		if len(cells) < 2 {
			return false
		}
		left, right := edgeOf(cells[0], -1), edgeOf(cells[1], 1)
		if left == nil || right == nil || left.Name == "mtext" || right.Name == "mtext" {
			return false
		}
		end, begin := printedText([]*Node{scriptCore(left)}), printedText([]*Node{scriptCore(right)})
		return !among(end, lineSigns+"+−") && !among(begin, lineSigns) && (!gapless || among(begin, "+−-"))
	})
}

var zeroLength = regexp.MustCompile(`^0(\.0+)?(em|pt)?$`)

// edgeOf is the first element (step 1) or the last (step -1) that a cell prints, nil for an empty one.
func edgeOf(cell *Node, step int) *Node {
	elements := cell.Elements()
	if step < 0 {
		elements = slices.Clone(elements)
		slices.Reverse(elements)
	}
	for _, element := range elements {
		if found := leafAt(element, step); found != nil && printedText([]*Node{found}) != "" {
			return found
		}
	}
	return nil
}
