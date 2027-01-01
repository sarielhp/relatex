package mathexport

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// A pair in round brackets beside "=" or "∈", "G = (V, E)", is heard as "the interval from cap v to cap e, not including
// cap v or cap e" (MathCAT's rule "interval"). Nothing in the source tells a pair from an open interval, so only a pair
// that the print shows to be one stays, "x ∈ (0, 1)"; any other is marked and read as printed (pairIsNoInterval).
// The mark is the form prefix on the comma: it belongs to the part after it, so the brackets hold no two parts with a
// comma between, and are read as printed. The form chooses only an operator's own spaces, and the collector writes every
// comma's, so nothing looks different; it is MathML 3, so the EPUB has it too, where an intent is data (decision 114,
// amendment 2026-12-24).

// setSigns stand beside sets, so a pair beside one can be an interval; elementSigns after a pair say that it is none.
const (
	setSigns     = "∈∉∋∌⊂⊃⊆⊇⊄⊅⊈⊉⊊⊋∪∩⊔⊓∖\\×"
	elementSigns = "∈∉"
	closingSigns = ")]}⟩|‖⌉⌋′!\u2061"
	brackets     = "()[]{}"
)

// pair is a group in round brackets with two parts and the comma between them.
type pair struct {
	open, shut, comma *Node
	parts             [2][]*Node
}

// markPairs marks every pair of a formula that is no interval; it reports whether there was one.
func markPairs(root *Node) bool {
	changed := false
	for _, row := range withSelf(root) {
		if !slices.Contains(speechRows, row.Name) {
			continue
		}
		for _, found := range pairsOf(row) {
			if pairIsNoInterval(found) {
				found.comma.SetAttribute("form", "prefix")
				changed = true
			}
		}
	}
	return changed
}

// pairsOf are the pairs between two round or square brackets of a row that match; the closing square one can carry a script, [A, B]_−.
func pairsOf(row *Node) []pair {
	pairs, open := []pair{}, []int{}
	children := row.Elements()
	for index, child := range children {
		sign := fenceText(child)
		if scripted := fenceText(scriptCore(child)); scripted == "]" {
			sign = scripted
		}
		if sign == "(" || sign == "[" {
			open = append(open, index)
		}
		if sign != ")" && sign != "]" || len(open) == 0 {
			continue
		}
		start := open[len(open)-1]
		open = open[:len(open)-1]
		if fenceText(children[start])+sign != "()" && fenceText(children[start])+sign != "[]" {
			continue // a half-open interval
		}
		if found, ok := pairIn(row, children, start, index); ok {
			pairs = append(pairs, found)
		}
	}
	return pairs
}

// pairIn is the pair between the brackets at two places of a row.
func pairIn(row *Node, children []*Node, start, stop int) (pair, bool) {
	inside := children[start+1 : stop]
	holder, commas := topCommas(row, inside)
	if len(commas) != 1 || !plainComma(commas[0]) {
		return pair{}, false
	}
	if holder != row {
		inside = holder.Elements()
	}
	at := slices.Index(inside, commas[0])
	found := pair{open: children[start], shut: children[stop], comma: commas[0], parts: [2][]*Node{inside[:at], inside[at+1:]}}
	return found, printedText(found.parts[0]) != "" && printedText(found.parts[1]) != ""
}

// topCommas are the commas and semicolons of a group outside all inner brackets, and the row they stand in.
func topCommas(row *Node, nodes []*Node) (holder *Node, commas []*Node) {
	printed := slices.DeleteFunc(slices.Clone(nodes), func(node *Node) bool { return node.Name == "mspace" })
	if len(printed) == 1 && printed[0].Name == "mrow" {
		return topCommas(printed[0], printed[0].Elements())
	}
	depth := 0
	for _, node := range printed {
		switch fenceText(node) {
		case "(", "[", "{", "⟨":
			depth++
		case ")", "]", "}", "⟩":
			depth--
		case ",", ";":
			if depth == 0 {
				commas = append(commas, node)
			}
		}
	}
	return row, commas
}

// plainComma reports whether a node is a comma whose spaces the collector wrote, which its form would else decide.
func plainComma(node *Node) bool {
	return node.Name == "mo" && tokenString(node) == "," && node.Has("lspace") && node.Has("rspace") && !node.Has("form")
}

func printedText(nodes []*Node) string {
	var text strings.Builder
	for _, node := range nodes {
		for _, part := range withSelf(node) {
			text.WriteString(strings.TrimSpace(strings.Join(part.Texts(), "")))
		}
	}
	return text.String()
}

// pairIsNoInterval reports whether the print shows no interval, so that the pair is read as printed, which is true of any pair. An interval
// stands beside another sign of sets than the ∈ that follows an element, "(x, y) ∈ R", or has an infinite end; in square brackets it has a
// number for an end, or it is [a, b], unless that equals something, [a, b] = ab − ba; in round ones such a pair equals I or J. Twice the same
// in square brackets, [G, G], is none. MathCAT hears a pair after a name as its arguments, u(0, 1), and one alone or with brackets in a part
// as printed.
func pairIsNoInterval(p pair) bool {
	ends := [2]string{norm.NFKC.String(printedText(p.parts[0])), norm.NFKC.String(printedText(p.parts[1]))}
	square, before, after := fenceText(p.open) == "[", beside(p.open, -1), beside(p.shut, 1)
	left, right := signOf(before), signOf(after)
	letters := ends == [2]string{"a", "b"}
	number := aNumber.MatchString(ends[0]) || aNumber.MatchString(ends[1])
	named := left == "=" && namesInterval(beside(before, -1)) || right == "=" && namesInterval(beside(after, 1))
	switch {
	case strings.ContainsAny(ends[0]+ends[1], "∞"+brackets):
		return false
	case square && ends[0] == ends[1], among(right, elementSigns) && !among(left, setSigns):
		return true
	case among(left, setSigns), among(right, setSigns), named && (letters || number):
		return false
	case square && letters:
		return left == "=" || right == "=" || fenceText(p.shut) != "]"
	case square:
		return !number
	}
	return left+right != "" && (before == nil || before.Name == "mtext" || left != "" && !among(left, closingSigns))
}

// aNumber is a number that is an end of an interval, −π or 0.5.
var aNumber = regexp.MustCompile(`^[−+-]?[\d.,%π]+$`)

func namesInterval(node *Node) bool {
	letter := letterOf(node)
	return letter == 'I' || letter == 'J'
}

// beside is the element printed next to node on one side of it, inside a row's wrappers; nil at the end of its formula,
// cell or script.
func beside(node *Node, step int) *Node {
	for node != nil && node.Parent != nil && slices.Contains(speechRows, node.Parent.Name) {
		siblings := node.Parent.Elements()
		for at := slices.Index(siblings, node) + step; at >= 0 && at < len(siblings); at += step {
			if found := leafAt(siblings[at], step); found != nil {
				return found
			}
		}
		if node = node.Parent; !slices.Contains(speechWrappers, node.Name) {
			return nil
		}
	}
	return nil
}

// leafAt is the first element (step 1) or the last (step -1) a node prints, nil for one that prints nothing.
func leafAt(node *Node, step int) *Node {
	if node.Name == "mspace" || node.Name == "mphantom" || strings.HasPrefix(node.Name, "annotation") || invisibleOperator(node) && tokenString(node) != "\u2061" {
		return nil
	}
	if !slices.Contains(speechWrappers, node.Name) {
		return node
	}
	elements := node.Elements()
	if step < 0 {
		slices.Reverse(elements)
	}
	for _, child := range elements {
		if found := leafAt(child, step); found != nil {
			return found
		}
	}
	return nil
}

// among reports whether a sign is one of several.
func among(sign, signs string) bool { return sign != "" && strings.Contains(signs, sign) }

// signOf is the operator a node is, "" for any other.
func signOf(node *Node) string {
	if node == nil || node.Name != "mo" {
		return ""
	}
	return strings.TrimSpace(tokenString(node))
}

// letterOf is the one letter a node is, scripts and accents left out, 0 for any other.
func letterOf(node *Node) rune {
	for node != nil && node.Name != "mi" {
		if !slices.Contains(speechScripts, node.Name) && !slices.Contains(speechWrappers, node.Name) || len(node.Elements()) == 0 {
			return 0
		}
		node = node.Elements()[0]
	}
	if node == nil {
		return 0
	}
	letters := []rune(norm.NFKC.String(strings.TrimSpace(tokenString(node))))
	if len(letters) != 1 || !unicode.IsLetter(letters[0]) {
		return 0
	}
	return letters[0]
}
