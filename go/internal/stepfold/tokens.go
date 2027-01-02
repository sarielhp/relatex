package stepfold

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/pagetree"
)

// gap is the token of a wide space or of the end of a table's cell: what stands behind it may be another formula.
const gap = "gap"

func elements(n *pagetree.Node) []*pagetree.Node {
	var children []*pagetree.Node
	for _, child := range n.Children {
		if child.Name != "" {
			children = append(children, child)
		}
	}
	return children
}

// invisible are the signs a formula holds for a reader program only: function application, times, comma, plus.
var invisible = strings.NewReplacer("\u2061", "", "\u2062", "", "\u2063", "", "\u2064", "", "\u200b", "", "\u00a0", " ")

// plain is a token's text without them and without TeX annotations.
func plain(n *pagetree.Node) string {
	if strings.HasPrefix(n.Name, "annotation") {
		return ""
	}
	if n.Name == "" {
		return strings.TrimSpace(invisible.Replace(n.Text))
	}
	var text strings.Builder
	for _, child := range n.Children {
		text.WriteString(plain(child))
	}
	return strings.TrimSpace(text.String())
}

// words is the text of several tokens, a space between them.
func words(side []*pagetree.Node) string {
	all := make([]string, 0, len(side))
	for _, t := range side {
		all = append(all, plain(t))
	}
	return strings.Join(all, " ")
}

const (
	opening = "([{⟨⌈⌊"
	closing = ")]}⟩⌉⌋"
	bars    = "|‖∥∣"
	// binary joins two parts of a side: a line that begins with one goes on with the line above it.
	binary = "+−-±∓×·⋅∘/∗*⊗⊕⊙∪∩⊔⊎∖\\"
	// other are the further signs that say nothing of how a side stands to the next one.
	other = "∑∏∫∬∮⋃⋂⨁⨂⨆∂𝜕𝛛∇!′″‴%…⋯⋱⋮.√∞□△⊤⊥†‡♯♭∅⋆★ℓ"
)

func operatorIn(n *pagetree.Node, signs string) bool {
	sign := plain(n)
	return n.Name == "mo" && sign != "" && strings.Contains(signs, sign)
}

// tokens are the parts of a formula on its top level: what stands in a fence, a fraction or a root is one. Spaces that are together
// most of a quad or more become a gap; TeX's spaces around signs are smaller, and go.
func tokens(n *pagetree.Node) []*pagetree.Node {
	var all []*pagetree.Node
	width := 0.0
	for _, part := range parts(n) {
		if part.node == nil {
			width += part.space
			continue
		}
		if width >= 0.6 {
			all = append(all, &pagetree.Node{Name: gap})
		}
		all, width = append(all, part.node), 0
	}
	return all
}

// part is a token, or a space of so many em.
type part struct {
	node  *pagetree.Node
	space float64
}

func parts(n *pagetree.Node) []part {
	children := elements(n)
	switch n.Name {
	case "mspace":
		return []part{{space: widthOf(n)}}
	case "mphantom":
		return []part{{space: 1}}
	case "maligngroup", "malignmark", "annotation", "annotation-xml":
		return nil
	case "mi", "mn", "mo", "mtext":
		if plain(n) == "" {
			return []part{{space: 0.3 * float64(strings.Count(n.TextContent(), "\u00a0"))}}
		}
		return []part{{node: n}}
	case "mrow":
		if len(children) == 1 && signOf(n) != "" || fenced(children) {
			return []part{{node: n}}
		}
	case "math", "semantics", "mstyle", "mtd", "mpadded", "mtr", "mlabeledtr":
	default:
		return []part{{node: n}}
	}
	var all []part
	for _, child := range children {
		if child.Name == "mtd" && len(all) > 0 {
			all = append(all, part{space: 1})
		}
		all = append(all, parts(child)...)
	}
	return all
}

// widthOf is a space's width in em; a width that cannot be read counts as wide.
func widthOf(space *pagetree.Node) float64 {
	width, _ := space.Attr("width")
	for unit, size := range map[string]float64{"em": 1, "pt": 10} {
		if number, ok := strings.CutSuffix(width, unit); ok {
			if value, err := strconv.ParseFloat(number, 64); err == nil {
				return value / size
			}
		}
	}
	if width == "" {
		return 0
	}
	return 1
}

// fenced reports a group from its opening bracket or bar to the one that closes it: (b) ≥ (c) is none.
func fenced(children []*pagetree.Node) bool {
	last := len(children) - 1
	if last < 1 || !operatorIn(children[0], opening+bars) || !operatorIn(children[last], closing+bars) {
		return false
	}
	depth := 0
	for _, child := range children[1:last] {
		if depth += nesting(child); depth < 0 || operatorIn(children[0], bars) && operatorIn(child, bars) {
			return false
		}
	}
	return depth == 0
}

// base is what the marks above, below and beside a token belong to.
func base(t *pagetree.Node) *pagetree.Node {
	for {
		children := elements(t)
		switch t.Name {
		case "msub", "msup", "msubsup", "mover", "munder", "munderover", "mmultiscripts":
			if len(children) == 0 {
				return t
			}
			t = children[0]
		case "mrow", "mstyle", "mpadded":
			if len(children) != 1 {
				return t
			}
			t = children[0]
		default:
			return t
		}
	}
}

// nesting is 1 for an opening bracket and -1 for a closing one, which may carry an exponent: ( … )².
func nesting(t *pagetree.Node) int {
	switch sign := base(t); {
	case operatorIn(sign, opening):
		return 1
	case operatorIn(sign, closing):
		return -1
	}
	return 0
}

var (
	nameLike = regexp.MustCompile(`^[\p{L}\p{M}\p{N} .'’-]+$`)
	linkWord = regexp.MustCompile(`^\s*(and|or|where|if|iff|for|with|when|whenever|so|thus|hence|but|then|that|such|on|in|as|provided|unless|subject|mod)\b`)
	reason   = regexp.MustCompile(`(?i)^\s*[(\[]?\s*(by|since|because|from|using|see|due|thanks|via)\b`)
	word     = regexp.MustCompile(`(?i)[a-z]{2}|[a-z]\.\s?[a-z]\.`)
	// limited is a word that makes a condition of a reason: by Lemma 3, for n ≥ 5.
	limited = regexp.MustCompile(`(?i)\b(for|if|when|whenever|where|provided|unless|assuming|as|every|all|any|let|while|until|some|large|small|enough|sufficiently|taking|choosing)\b`)
	// joined begins a second formula, not a condition on the first.
	joined = regexp.MustCompile(`(?i)^\s*(and|or|so|thus|hence|but|then|i\.\s?e|that)\b`)
)

// ordinary reports a token that is part of a value: a name, a number, a known operator, a fraction. Any sign not known here may be a
// relation, a quantifier or a word of logic, and then the two ends say something else than the chain.
func ordinary(t *pagetree.Node) bool {
	t = base(t)
	text := plain(t)
	switch t.Name {
	case "mo":
		return strings.Contains(binary+other+opening+closing+bars, text) || strings.Trim(text, bars) == "" || nameLike.MatchString(text) && !linkWord.MatchString(text)
	case "mi":
		first, _ := utf8.DecodeRuneInString(text)
		return (unicode.IsLetter(first) || unicode.IsDigit(first)) && !linkWord.MatchString(text) || strings.Contains(binary+other, text)
	case "mtext":
		return nameLike.MatchString(text) && !linkWord.MatchString(strings.ToLower(text))
	case "mrow":
		return fenced(elements(t)) || !holdsRelation(t)
	case "menclose", "mtable":
		return !holdsRelation(t)
	}
	return true
}

// holdsRelation finds a relation that no bracket closes in: one over a brace, in a box, in the cases of a definition.
func holdsRelation(t *pagetree.Node) bool {
	found := false
	t.Walk(func(part *pagetree.Node) { found = found || part.Name == "mo" && known(plain(part)) })
	return found
}

// wordy reports a token that is text between formulas, and not a name in one.
func wordy(n *pagetree.Node) bool {
	found := false
	n.Walk(func(part *pagetree.Node) {
		if text := plain(part); part.Name == "mtext" && word.MatchString(text) || (part.Name == "mi" || part.Name == "mo") && linkWord.MatchString(text) {
			found = true
		}
	})
	return found
}

// reasonAt reports that the author's reason for the step begins at a token: "(by Lemma 3)", "[since a ≤ b]".
func reasonAt(all []*pagetree.Node, i int) bool {
	if operatorIn(all[i], opening) && i+1 < len(all) {
		i++
	}
	text := false
	all[i].Walk(func(part *pagetree.Node) { text = text || part.Name == "mtext" })
	return text && reason.MatchString(plain(all[i]))
}

// onlyReason reports words that give a reason and limit nothing: the short form holds without them.
func onlyReason(tail []*pagetree.Node) bool {
	return len(tail) > 0 && reasonAt(tail, 0) && !limited.MatchString(words(tail))
}
