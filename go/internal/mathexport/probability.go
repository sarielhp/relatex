package mathexport

import (
	"slices"
	"strings"
)

// What stands in a formula of probability is named by the letters and words around it (decision 215, amendment 2026-12-27): the tilde before a
// distribution, the bar of a condition in an index, and the braces of an expectation, which MathCAT hears as a set.

const (
	drawnFrom = "is-distributed-as" // X ∼ 𝒩(0, 1): heard as "varies with"
	isAbout   = "is-about"          // λ ∼ 10^{-14}: the same
)

// expectations take their argument in braces as well, E{X}; distributions stand behind a tilde with their parameters.
var (
	expectations  = []string{"E", "P", "Pr", "pr", "Prob", "Var", "var", "Cov", "cov"}
	distributions = []string{"Bin", "Binomial", "Beta", "Gamma", "Ber", "Bern", "Bernoulli", "Poi", "Pois", "Poisson", "Exp", "Unif", "Uniform",
		"Dir", "Dirichlet", "Cat", "Categorical", "Mult", "Multinomial", "Normal", "Geom", "GP", "Laplace", "Lap", "Wishart"}
)

// tildeName is what a tilde between two things says, "" where nothing shows it.
func tildeName(tilde *Node) string {
	before, after := beside(tilde, -1), beside(tilde, 1)
	if before == nil || after == nil || signOf(before) != "" && !among(signOf(before), ")]}⟩|‖") {
		return ""
	}
	if isDistribution(after) || underExpectation(tilde) && namesMeasure(after) {
		return drawnFrom
	}
	if before.Name != "mn" && !insideScript(tilde) && isSize(after) {
		return isAbout
	}
	return ""
}

// isSize tells that a node is a number that can be the size of something, 60 or 10^{-4}: not 0 or 1, the names of classes and maps, nor a
// number with a letter at it, 4^n.
func isSize(node *Node) bool {
	core := scriptCore(node)
	text := strings.TrimSpace(tokenString(core))
	return core.Name == "mn" && text != "0" && text != "1" && (core != node || len([]rune(text)) > 1) &&
		!slices.ContainsFunc(withSelf(node), func(part *Node) bool { return part.Name == "mi" })
}

// isDistribution tells that a distribution begins at the node: a word for one, or a script N or U, before its parameters in round brackets; a
// plain N or U with two of them.
func isDistribution(node *Node) bool {
	open := beside(node, 1)
	if signOf(open) == "\u2061" {
		open = beside(open, 1)
	}
	if signOf(open) != "(" {
		return false
	}
	switch text := strings.TrimSpace(printedText(flatParts(scriptCore(node)))); {
	case slices.Contains(distributions, text), text == "𝒩", text == "𝒰":
		return true
	}
	letter := letterOf(node)
	return (letter == 'N' || letter == 'U') && parametersIn(open)
}

// parametersIn tells that the bracket and its partner hold a list that begins with 0 or has a σ, the parameters of a normal or uniform
// distribution: N(T, χ) counts zeros, and U(p, q) is a group.
func parametersIn(open *Node) bool {
	depth, list, known := 0, false, strings.TrimSpace(tokenString(scriptCore(beside(open, 1)))) == "0"
	for node := beside(open, 1); node != nil; node = beside(node, 1) {
		switch sign := signOf(scriptCore(node)); {
		case among(sign, "([{⟨"):
			depth++
		case among(sign, ")]}⟩"):
			if depth--; depth < 0 {
				return list && known
			}
		case sign == "," && depth == 0:
			list = true
		}
		known = known || strings.ContainsRune("σΣ", max(letterOf(node), ' '))
	}
	return false
}

// underExpectation tells that a sign stands in the index of an E, a P or a Pr, also in one line of several.
func underExpectation(node *Node) bool {
	for ; node.Parent != nil; node = node.Parent {
		parent := node.Parent
		if slices.Contains(speechScripts, parent.Name) {
			return slices.Index(parent.Elements(), node) == 1 && parent.Name != "msup" && parent.Name != "mover" && takesExpectation(parent.Elements()[0])
		}
		if !slices.Contains(speechWrappers, parent.Name) && !slices.Contains([]string{"mtable", "mtr", "mtd"}, parent.Name) {
			return false
		}
	}
	return false
}

// namesMeasure tells that a letter can name a distribution: a Greek letter, p, q or some capitals; x ∼ y are two neighbours, A ∼ B two events.
func namesMeasure(node *Node) bool {
	letter := letterOf(node)
	return letter >= 'Α' && letter <= 'ω' || letter != 0 && strings.ContainsRune("pqDFGNPQU", letter)
}

// takesExpectation tells that a node is one of the letters and words for an expectation, a probability or a variance; a script or Fraktur P is a
// set of sets.
func takesExpectation(node *Node) bool {
	if node != nil && signOf(node) == "\u2061" {
		node = beside(node, -1)
	}
	if node == nil {
		return false
	}
	if letter := letterOf(node); letter != 0 {
		return letter == 'E' || letter == 'P' && !strings.ContainsAny(tokenString(scriptCore(node)), "𝒫𝓟𝔓𝕻")
	}
	core := scriptCore(node)
	return core.Name != "mo" && slices.Contains(expectations, strings.TrimSpace(tokenString(core)))
}

// expectationBraces sets the braces behind an E, and what they hold, in a row that is read as printed: MathCAT hears "E the set X".
func expectationBraces(row *Node) bool {
	children := row.Elements()
	for open, child := range children {
		if child.Get("stretchy") != "false" || row.Has("intent") || !opensExpectation(child) {
			continue
		}
		shut := closingBrace(children, open)
		if shut <= open+1 || children[shut].Get("stretchy") != "false" || !standsAlone(children[open+1:shut]) ||
			slices.ContainsFunc(children[open+1:shut], namedPart) {
			continue
		}
		inner := &Node{Name: "mrow"}
		inner.setElements(slices.Clone(children[open+1 : shut]))
		inner.SetAttribute("arg", "braced")
		group := &Node{Name: "mrow", Parent: row}
		group.setElements([]*Node{child, inner, children[shut]})
		group.SetAttribute("intent", bracesRead)
		row.setElements(append(append(slices.Clone(children[:open]), group), children[shut+1:]...))
		expectationBraces(row)
		return true
	}
	return false
}

// namedPart tells that a node is or holds an argument of an intent around it, which must stay in its reach.
func namedPart(node *Node) bool {
	return slices.ContainsFunc(withSelf(node), func(part *Node) bool { return part.Has("arg") })
}

const bracesRead = "_(_open-brace,$braced,_close-brace)"

// closingBrace is the place of the brace that closes the one at open, without a script; -1 when there is none.
func closingBrace(children []*Node, open int) int {
	depth := 0
	for i := open + 1; i < len(children); i++ {
		switch sign := signOf(children[i]); {
		case sign == "{":
			depth++
		case sign == "}" && depth == 0:
			return i
		case sign == "}":
			depth--
		}
	}
	return -1
}
