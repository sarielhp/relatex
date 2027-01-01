package mathexport

import "strings"

import "slices"

// Two places where the collector's MathML follows TeX's math list closer than the formula's reading
// (decision 114, amendment 2026-11-15, found by the 100-formula MathCAT sample): a number TeX sets
// as digits, a period and digits, and a script TeX sets on an empty box after its base ({}^{-1},
// A{}'). Both are regrouped for speech; no glyph, space or stretch changes.

// scriptable are the elements a script written on an empty box belongs to.
var scriptable = []string{"mi", "mn", "mrow", "msub", "msup", "msubsup", "mfrac", "msqrt", "mroot"}

// emptyBaseScript: an msub, msup or msubsup whose base is an empty row, TeX's {} before a script.
func emptyBaseScript(node *Node) bool {
	if !slices.Contains([]string{"msub", "msup", "msubsup"}, node.Name) || len(node.Elements()) < 2 {
		return false
	}
	base := node.Elements()[0]
	return base.Name == "mrow" && len(base.Elements()) == 0 && len(textsOf(base)) == 0
}

// attachScripts makes a script on an empty box the script of the element before it: MathCAT reads
// "Σ{}^{-1}" as "sigma, pre super negative 1" (the prescript of what follows) but "sigma to the
// negative 1 power" when the script has its base. A script with nothing before it (a prescript:
// {}^{14}C) or after an operator, a space or text stays as it is, and so does one that the formula shows to be that of the
// letter after it (prescripts.ofNext).
func attachScripts(row *Node, known prescripts) {
	children := row.Elements()
	result := make([]*Node, 0, len(children))
	for index, child := range children {
		if len(result) > 0 && emptyBaseScript(child) && attachable(result[len(result)-1]) &&
			!known.ofNext(result[len(result)-1], child, children[index+1:]) {
			base := result[len(result)-1]
			if joinSameScript(base, child) {
				continue
			}
			child.setElements(append([]*Node{base}, child.Elements()[1:]...))
			result[len(result)-1] = child
			continue
		}
		result = append(result, child)
	}
	row.setElements(result)
}

// joinSameScript puts the script of an empty box beside that of the element before it, where both are superscripts or both
// subscripts: {}^a{}^b is printed on one line, and a superscript of a superscript stands higher (papers4/1142).
func joinSameScript(before, script *Node) bool {
	if before.Name != script.Name || script.Name == "msubsup" {
		return false
	}
	parts := before.Elements()
	if len(parts) != 2 {
		return false
	}
	row := &Node{Name: "mrow", Parent: before}
	row.setElements([]*Node{parts[1], script.Elements()[1]})
	before.setElements([]*Node{parts[0], row})
	return true
}

// attachable: an element that can be a script's base, and not an accent box (the accent groups with
// the base after it).
func attachable(node *Node) bool {
	if !slices.Contains(scriptable, node.Name) {
		return false
	}
	_, accent := accentBox(node)
	return !accent
}

// digits: an mn of decimal digits only.
func digits(node *Node) bool {
	text := tokenString(node)
	if node.Name != "mn" || text == "" {
		return false
	}
	for _, character := range text {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

// decimalPoint: the period TeX sets between the digits of a number, with no space around it.
func decimalPoint(node *Node) bool {
	if node.Name != "mo" || tokenString(node) != "." {
		return false
	}
	for _, attribute := range node.Attrs {
		if attribute.Prefix != "" || attribute.Name != "lspace" && attribute.Name != "rspace" || attribute.Value() != "0" {
			return false
		}
	}
	return true
}

// numerals: an mn of digits, plain or bold (𝟏.𝟏𝟔).
func numerals(node *Node) bool {
	text := tokenString(node)
	return node.Name == "mn" && text != "" && strings.Trim(strings.Map(plainDigit, text), "0123456789") == ""
}

// mergeDecimals writes digits, a decimal point and digits as one mn: MathCAT reads 0.2 inside a
// list ([0.2, 0.4]) as "0 dot 2". The number keeps the first mn's attributes and shows the same
// characters in the same font, and the point had no space around it.
func mergeDecimals(row *Node) {
	children := row.Elements()
	result := make([]*Node, 0, len(children))
	for index := 0; index < len(children); index++ {
		child := children[index]
		if index+2 < len(children) && decimalPoint(children[index+1]) && numerals(child) && numerals(children[index+2]) {
			child.join(children[index+1])
			child.join(children[index+2])
			index += 2
		} else if index+2 < len(children) && decimalPoint(children[index+1]) && numerals(child) && scriptedNumerals(children[index+2]) {
			// 104.48°, 10.5²: the number is the base of the script.
			last := children[index+2].Elements()[0]
			child.join(children[index+1])
			child.join(last)
			children[index+2].setElements(append([]*Node{child}, children[index+2].Elements()[1:]...))
			child = children[index+2]
			index += 2
		}
		result = append(result, child)
	}
	row.setElements(result)
}

// scriptedNumerals: digits with a script.
func scriptedNumerals(node *Node) bool {
	parts := node.Elements()
	return slices.Contains([]string{"msup", "msub", "msubsup"}, node.Name) && len(parts) > 1 && numerals(parts[0])
}

// A grouped \cdots prints three centered dots. Without a literal name
// MathCAT reads three multiplications, even between commas (sample 76).
// Keep each operator and its spacing. Never subsume an operand or intent.
func nameCenteredDots(row *Node) {
	if row.Name != "mrow" || len(row.Attrs) != 0 {
		return
	}
	dots := row.Elements()
	if len(dots) != 3 {
		return
	}
	for _, dot := range dots {
		if dot.Name != "mo" || tokenString(dot) != "⋅" || len(dot.Elements()) != 0 {
			return
		}
		for _, attr := range dot.Attrs {
			if attr.Expanded() != "lspace" && attr.Expanded() != "rspace" {
				return
			}
		}
	}
	row.SetAttribute("intent", "dot-dot-dot")
}
