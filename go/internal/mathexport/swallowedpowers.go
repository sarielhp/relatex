package mathexport

import "slices"

// MathCAT drops what an exponent says before the first part that it speaks with an article: e^{-x²/2} is heard as "e raised to the fraction
// with numerator x squared", the minus is lost. The name of the script says all of it, "e raised to negative the fraction with ... power"
// (decision 215, amendment 2026-12-27).

const raisedWords = "_raised,_to,$high,_power)"

// namesPower names a script with such an exponent on any base but a sign.
func namesPower(node *Node) bool {
	if node.Name != "msup" && node.Name != "msubsup" || node.Has("intent") || slices.ContainsFunc(node.Elements(), refersOutside) {
		return false
	}
	parts := node.Elements()
	base := flatParts(parts[0])
	if len(base) == 0 || len(base) == 1 && scriptCore(base[0]).Name == "mo" || !swallows(parts[len(parts)-1]) {
		return false
	}
	nameArgument("base", parts[:1])
	node.SetAttribute("intent", "_($base,"+powerWords(parts))
	return true
}

// namePowerOfBars names a pair of single bars of which the closing one carries such an exponent, |q|^{-c/12}.
func namePowerOfBars(row *Node) bool {
	children := row.Elements()
	last := len(children) - 1
	if row.Name != "mrow" || row.Has("intent") || last < 2 || signOf(children[0]) != "|" || slices.ContainsFunc(children, refersOutside) {
		return false
	}
	shut := children[last]
	parts := shut.Elements()
	if shut.Name != "msup" && shut.Name != "msubsup" || shut.Has("intent") || signOf(scriptCore(shut)) != "|" || !swallows(parts[len(parts)-1]) ||
		slices.ContainsFunc(flatParts(&Node{Name: "mrow", Children: row.Children[1 : len(row.Children)-1]}), printsBar) {
		return false
	}
	nameArgument("body", children[1:last])
	row.SetAttribute("intent", "_(_absolute,_value,_of,$body,_end,_absolute,_value,"+powerWords(parts))
	return true
}

func printsBar(node *Node) bool { return among(signOf(scriptCore(node)), "|∣‖") }

// namePowersOfBrackets names a group from its opening bracket to the closing one that carries such an exponent.
func namePowersOfBrackets(row *Node) bool {
	changed := namePowerOfBars(row)
	for at := 0; at < len(row.Elements()); at++ {
		children := row.Elements()
		node := children[at]
		if node.Name != "msup" && node.Name != "msubsup" || node.Has("intent") || slices.ContainsFunc(node.Elements(), refersOutside) {
			continue
		}
		parts := node.Elements()
		open := openingOf(children, at)
		if open < 0 || slices.ContainsFunc(children[open:at], refersOutside) || !swallows(parts[len(parts)-1]) || !fixedInside(children[open:at]) {
			continue
		}
		word := bracketWords[signOf(children[open])]
		if word == "" {
			continue
		}
		group := wrap(row, children[open], node)
		nameArgument("body", group.Elements()[1:at-open])
		group.SetAttribute("intent", "_(_open,"+word+",$body,_close,"+word+","+powerWords(parts))
		at, changed = open, true
	}
	return changed
}

func powerWords(parts []*Node) string {
	lower := ""
	if len(parts) == 3 {
		lower = lowerWords(parts[1]) + ","
	}
	nameArgument("high", parts[len(parts)-1:])
	return lower + raisedWords
}

// swallows tells that a part of the exponent said with an article comes behind something printed.
func swallows(raised *Node) bool {
	printed := false
	for _, node := range withSelf(raised) {
		if saidWithArticle(node) {
			return printed
		}
		printed = printed || len(node.Elements()) == 0 && printsSomething(node) && plainText(node) != ""
	}
	return false
}

const largeSigns = "∑∏∫∐⋃⋂⨁⨂∮⨄⨆⋁⋀"

// saidWithArticle: a fraction of more than two signs, a root, a table, a sign of absolute value, a large operator, and a function with a power,
// "the log squared of n", "the k power of, f of x", and a logarithm of more than a letter or a number, "the log of rho sub 1".
func saidWithArticle(node *Node) bool {
	switch node.Name {
	case "mfrac":
		return slices.ContainsFunc(node.Elements(), func(part *Node) bool {
			marks := flatParts(part)
			return len(marks) != 1 || len(marks[0].Elements()) > 0
		})
	case "msqrt", "mroot", "mtable":
		return true
	case "msup", "msubsup":
		return !node.Has("intent") && powerOfFunction(node)
	case "mi":
		return logOfTerm(node)
	}
	return node.Name == "mo" && among(signOf(node), "|∣"+largeSigns)
}

// logOfTerm tells a log or ln, without a script, of which the argument begins with neither a letter nor a number nor a sign.
func logOfTerm(node *Node) bool {
	if !isLogarithm(node) || node.Parent != nil && slices.Contains([]string{"msub", "msup", "msubsup"}, node.Parent.Name) {
		return false
	}
	next := beside(node, 1)
	if next != nil && tokenString(next) == "\u2061" {
		next = beside(next, 1)
	}
	switch {
	case next == nil || next.Name == "mn":
		return false
	case next.Name == "mi":
		return isLogarithm(next)
	case next.Name == "mo":
		return bracketStep(next) > 0 || printsBar(next)
	}
	return true
}

func isLogarithm(node *Node) bool {
	return node.Name == "mi" && slices.Contains([]string{"log", "ln"}, plainText(node))
}

// powerOfFunction tells that a script raises a logarithm, or a name before its argument.
func powerOfFunction(node *Node) bool {
	base := scriptCore(node)
	if base == nil || base.Name != "mi" {
		return false
	}
	if slices.Contains([]string{"log", "ln", "lg"}, plainText(base)) {
		return true
	}
	next := beside(node, 1)
	return next != nil && tokenString(next) == "\u2061"
}
