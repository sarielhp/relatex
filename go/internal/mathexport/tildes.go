package mathexport

import (
	"cmp"
	"slices"
	"strings"
)

// whatTildeSays is the name of any ∼: about, in front of a number or at the end of the text before one, and else what stands beside it tells.
func whatTildeSays(tilde *Node) string {
	if isBase(tilde) {
		return similarName(tilde)
	}
	if beside(tilde, -1) == nil && isNumberOrEnd(beside(tilde, 1)) && !inCell(tilde) && !insideScript(tilde) {
		return aboutSign
	}
	return cmp.Or(tildeName(tilde), similarName(tilde))
}

// similarName is what a tilde says that is no number's "about": a relation where it stands between two things, and the bare sign where nothing
// tells what it is: alone in a script, as a quotient's relation (X/∼), in a list (X, ∼), as a negation ∼p, and before a p or a Q, which may be
// a distribution. One with a mark or an index, \overset{iid}{∼} and ∼_2, is judged by what stands beside the whole of it.
func similarName(tilde *Node) string {
	outer := tilde
	for isBase(outer) {
		outer = outer.Parent
	}
	if outer != tilde && (tildeName(outer) == drawnFrom || saysIndependent(outer)) {
		return drawnFrom
	}
	before, after := beside(outer, -1), beside(outer, 1)
	switch {
	case before == nil && (after == nil || insideScript(outer) || after.Name == "mi" && !inCell(outer)):
		return tildeSign
	case among(signOf(before), "/([{⟨,;"), among(signOf(after), ")]}⟩,;"):
		return tildeSign
	case slices.Contains([]rune("pqPQ"), letterOf(after)):
		return tildeSign
	}
	return similarSign
}

// saysIndependent tells that a sign has iid over it, "independent and identically distributed": what follows is a distribution, whatever its name.
func saysIndependent(sign *Node) bool {
	return sign.Name == "mover" && slices.Contains([]string{"iid", "i.i.d."}, strings.TrimSpace(printedText(flatParts(sign.Elements()[1]))))
}

// labelsNumber tells that a letter counts things, so that a raised th is the ending of its ordinal number: i^{th}, N^{th}, but not σ^{th}.
func labelsNumber(node *Node) bool {
	return node.Name == "mi" && slices.Contains([]rune("dijklmnpqrstKLMN"), letterOf(node))
}
