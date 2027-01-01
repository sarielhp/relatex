package typstmath

import (
	"math"
	"slices"
	"strings"

	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// MathML forms the main writer delegates to: phantom accents, empty-base scripts,
// prime superscripts with subscripts, binom fences, stacked cases rows, brace tables,
// alignment tables and bold math variants (the 2026-12-11 Typst audit fixes).

// phantomAccentAt: LuaMML writes an accent over a scripted base as a mover over phantom
// mspaces, negative mspaces, then the real base as the next sibling (papers5/1185:
// \dot{x}^{[i]} is mover(mspace, ˙), -5.694pt, then msup(x, [i])). The accent belongs on
// that base, its scripts outside: dot(x)^([i]).
func (m *MathWriter) phantomAccentAt(nodes []*xmltree.Node, index int) (string, int, bool) {
	name, negative, ok := phantomAccent(nodes[index])
	struck := false
	if !ok {
		name, struck = struckPhantom(nodes[index])
		if !struck {
			return "", 0, false
		}
	}
	j := index + 1
	for j < len(nodes) && nodes[j].Name == "mspace" {
		negative = negative || negativeSpace(nodes[j])
		j++
	}
	// The LuaMML signature pulls the cursor back over the base with negative mspaces; a
	// space-only base without them is an ordinary space under an accent.
	if j >= len(nodes) || !negative {
		return "", 0, false
	}
	if _, _, ok := phantomAccent(nodes[j]); ok {
		return "", 0, false
	}
	core, sub, sup, scripted := m.scriptParts(nodes[j])
	coreText := m.node(core)
	// A struck bar pulled back over several nodes (\fcomd{\|x\|}) has no one base here; only a
	// letter or number is taken.
	if coreText == "" || struck && core.Name != "mi" && core.Name != "mn" {
		return "", 0, false
	}
	accented := strings.Replace(name, accentHole, argument(coreText), 1)
	if !scripted {
		return accented, j - index + 1, true
	}
	if primes, isPrime := primeCount(sup); isPrime {
		accented += strings.Repeat("'", primes)
		if sub != "" {
			accented += "_" + group(sub)
		}
		return accented, j - index + 1, true
	}
	return attach(accented, sub, sup), j - index + 1, true
}

// accentHole marks where the base goes in an accent chain ("dot(macron(\x00))").
const accentHole = "\x00"

// phantomAccent reports the accent of a mover/munder over a base of only mspaces (possibly
// in a row with trailing mspaces that pull the cursor back over the real base), and whether
// that row already carries a negative-width mspace.
func phantomAccent(node *xmltree.Node) (string, bool, bool) {
	switch node.Name {
	case "mpadded", "mstyle":
		if elements := node.Elements(); len(elements) == 1 {
			return phantomAccent(elements[0])
		}
	case "mrow":
		return phantomAccentRow(node.Elements())
	case "mover", "munder":
		return phantomAccentMark(node)
	}
	return "", false, false
}

// struckPhantom: a \pmb row of one accent over phantom copies (\pmb{\overline{\phantom{a}}},
// papers6/0519's \fcom): one heavy bar, accenting what the cursor is pulled back over.
func struckPhantom(node *xmltree.Node) (string, bool) {
	if node.Name != "mrow" {
		return "", false
	}
	name, key, copies := "", "", 0
	for _, element := range node.Elements() {
		if element.Name == "mspace" {
			continue
		}
		core := pmbCore(element)
		mark, _, ok := phantomAccent(core)
		if !ok || copies > 0 && coreKey(core) != key {
			return "", false
		}
		name, key, copies = mark, coreKey(core), copies+1
	}
	return name, copies > 1
}

// phantomAccentRow: a row of a phantom accent and the mspaces that pull the cursor back.
func phantomAccentRow(elements []*xmltree.Node) (string, bool, bool) {
	if len(elements) == 0 {
		return "", false, false
	}
	name, negative, ok := phantomAccent(elements[0])
	if !ok {
		return "", false, false
	}
	for _, rest := range elements[1:] {
		if rest.Name != "mspace" {
			return "", false, false
		}
		negative = negative || negativeSpace(rest)
	}
	return name, negative, true
}

// phantomAccentMark: the mover/munder itself. Its base is mspaces or, for an accent over an accented phantom
// base (\dot{\bar{x}}), another phantom accent, which is set first.
func phantomAccentMark(node *xmltree.Node) (string, bool, bool) {
	children := node.Elements()
	if len(children) != 2 {
		return "", false, false
	}
	inner, negative := accentHole, false
	if !onlySpaces(children[0]) {
		var nested bool
		if inner, negative, nested = phantomAccent(children[0]); !nested {
			return "", false, false
		}
	}
	mark := children[1]
	if mark.Name != "mo" && mark.Name != "mi" {
		return "", false, false
	}
	table := underAccents
	if node.Name == "mover" {
		table = accents
	}
	name, ok := table[strtext.Strip(mark.Content())]
	if !ok {
		return "", false, false
	}
	return name + "(" + inner + ")", negative, true
}

// negativeSpace: an mspace that moves the cursor left.
func negativeSpace(node *xmltree.Node) bool {
	return node.Name == "mspace" && Length(node.Attrs["width"]) < 0
}

// onlySpaces: a subtree of nothing but mspaces (and at least one).
func onlySpaces(node *xmltree.Node) bool {
	if node.Name == "mspace" {
		return true
	}
	if node.Name != "mrow" && node.Name != "mpadded" {
		return false
	}
	elements := node.Elements()
	if len(elements) == 0 {
		return false
	}
	for _, element := range elements {
		if !onlySpaces(element) {
			return false
		}
	}
	return true
}

// groupAt: a node group at a sequence position that prints as one token: \pmb's
// overstruck copies (pmbAt), an accent over phantom copies (phantomAccentAt) or integral signs pulled together (integralsAt).
func (m *MathWriter) groupAt(nodes []*xmltree.Node, index int) (string, int, bool) {
	if text, consumed, ok := m.pmbAt(nodes, index); ok {
		return text, consumed, true
	}
	if text, ok := m.bmOverstrike(nodes, index); ok {
		return text, bmCopies, true
	}
	if text, consumed, ok := m.integralsAt(nodes, index); ok {
		return text, consumed, true
	}
	return m.phantomAccentAt(nodes, index)
}

// bmCopies: the nodes of a bm.sty overstrike: three copies and the two kerns between them.
const bmCopies = 5

// bmRaise is bm.sty's \raise1.5\dimen@: the middle copy stands 1.5 kerns high.
const bmRaise = 1.5

// bmKernPrecision: how far a recorded kern may stand from the exact one, LuaMML writing an
// mspace width with three decimals (luamml-convert.lua: %.3fpt), half a unit of the last.
const bmKernPrecision = 0.0005

// bmOverstrike: bm.sty's poor man's bold (\bm on a symbol its fonts have no bold of,
// mathptmx's \Sigma, \mu: case 20261217-m2-math-tokens, papers/0134), recorded exactly as
// \bm@pmb@@ sets it: \rlap{copy} \kern\dimen@ \raise1.5\dimen@\rlap{copy} \kern\dimen@ copy.
// That is a zero-width copy on the baseline, a kern, a zero-width copy raised by 1.5 kerns,
// the same kern, and the copy at its own positive width on the baseline: one bold symbol,
// where the copies side by side read as the symbol thrice. \dimen@ is \mkern.4mu at the
// current style's size; the 1.5 ratio of raise to kern holds at every size and style.
func (m *MathWriter) bmOverstrike(nodes []*xmltree.Node, index int) (string, bool) {
	if index+bmCopies > len(nodes) {
		return "", false
	}
	first, kern, middle, kernAgain, last := nodes[index], nodes[index+1], nodes[index+2], nodes[index+3], nodes[index+4]
	if !bmCopy(first, false) || !bmCopy(middle, false) || !bmCopy(last, true) ||
		kern.Name != "mspace" || kernAgain.Name != "mspace" {
		return "", false
	}
	gap := Length(kern.Attrs["width"])
	if gap <= 0 || kern.Attrs["width"] != kernAgain.Attrs["width"] {
		return "", false
	}
	if bmOffset(first) != 0 || bmOffset(last) != 0 ||
		math.Abs(bmOffset(middle)-float64(bmRaise*gap)) > bmRaise*bmKernPrecision {
		return "", false
	}
	key := coreKey(pmbCore(last))
	if coreKey(pmbCore(first)) != key || coreKey(pmbCore(middle)) != key {
		return "", false
	}
	rendered := m.node(pmbCore(last))
	if !oneToken(rendered) {
		return "", false
	}
	return "bold(" + rendered + ")", true
}

// bmCopy: an overstrike copy: an mpadded of zero width (an \rlap), or of positive width (the
// last copy, set in full).
func bmCopy(node *xmltree.Node, full bool) bool {
	width, ok := node.Attrs["width"]
	if node.Name != "mpadded" || !ok {
		return false
	}
	if full {
		return Length(width) > 0
	}
	return Length(width) == 0
}

// bmOffset: a copy's recorded voffset (none is 0).
func bmOffset(node *xmltree.Node) float64 {
	return Length(node.Attrs["voffset"])
}

// drawnAccent: name(base); a drawn rule over a blank base (\overline{\parbox{7pt}{}},
// papers6/0519's \fcoml) still has the base's declared width to draw over, where
// overline("") draws nothing.
func (m *MathWriter) drawnAccent(name string, base *xmltree.Node) string {
	rendered := argument(m.node(base))
	if rendered == `""` && (name == "overline" || name == "underline") {
		if width, height, ok := blankBaseBox(base); ok {
			return name + "(#box(width: " + formatPt(width) + "pt, height: " + formatPt(height) + "pt))"
		}
	}
	return name + "(" + rendered + ")"
}

// blankBaseBox: the box a blank accent base declares (the outermost mpadded with a positive
// width down the single-child chain, and its height: \overline{\parbox{7pt}{}}'s 6.974pt
// by 5.778pt), so the rule stands as high over the baseline as LaTeX draws it.
func blankBaseBox(node *xmltree.Node) (float64, float64, bool) {
	for node != nil {
		if node.Name == "mpadded" {
			if width := Length(node.Attrs["width"]); width > 0 {
				return width, max(Length(node.Attrs["height"]), 0), true
			}
		}
		elements := node.Elements()
		if len(elements) != 1 {
			return 0, 0, false
		}
		node = elements[0]
	}
	return 0, 0, false
}

// pmbAt: \pmb is LuaMML's overstrike of identical copies pulled back over one another
// (papers6/0519: \pmb{\vee} is three ∨ glyphs at -width mspaces, the middle copy
// voffset): one bold copy is what \pmb prints, where the copies side by side read as
// the symbol thrice. An optional leading negative mspace opens the group; copies are
// separated by a negative mspace (the pull-back, its width the copy's) and a small
// positive one.
func (m *MathWriter) pmbAt(nodes []*xmltree.Node, index int) (string, int, bool) {
	at := index
	if at < len(nodes) && nodes[at].Name == "mspace" && negativeSpace(nodes[at]) {
		at++
	}
	// A copy then its pull-back opens every group; anything else costs no subtree key.
	if at+1 >= len(nodes) || nodes[at].Name == "mspace" || nodes[at+1].Name != "mspace" || !negativeSpace(nodes[at+1]) {
		return "", 0, false
	}
	var core *xmltree.Node
	key := ""
	copies := 0
	for at < len(nodes) {
		if nodes[at].Name == "mspace" {
			break
		}
		candidate := pmbCore(nodes[at])
		if copies == 0 {
			core, key = candidate, coreKey(candidate)
		} else if coreKey(candidate) != key {
			return "", 0, false
		}
		copies++
		at++
		if at >= len(nodes) || nodes[at].Name != "mspace" || !negativeSpace(nodes[at]) {
			break
		}
		// The pull-back takes back the copy's own declared width: a plain negative space
		// between equal symbols (\int\!\int) is spacing, not an overstrike.
		width := copyWidth(nodes[at-1])
		if pull := -Length(nodes[at].Attrs["width"]); width <= 0 || math.Abs(pull-width) > float64(0.05*width)+0.05 {
			return "", 0, false
		}
		at++
		if at < len(nodes) && nodes[at].Name == "mspace" && Length(nodes[at].Attrs["width"]) > 0 {
			at++
		}
	}
	if copies < 2 {
		return "", 0, false
	}
	rendered := m.node(core)
	if !oneToken(rendered) {
		return "", 0, false
	}
	return "bold(" + rendered + ")", at - index, true
}

// pmbCore: a \pmb copy's core under its mpadded/mstyle/row wrappers (the middle copy
// carries one mpadded layer more than its neighbours).
func pmbCore(node *xmltree.Node) *xmltree.Node {
	for {
		switch node.Name {
		case "mpadded", "mstyle", "mrow":
			elements := node.Elements()
			if len(elements) != 1 {
				return node
			}
			node = elements[0]
		default:
			return node
		}
	}
}

// copyWidth: a copy wrapper's declared width, when it carries one.
func copyWidth(node *xmltree.Node) float64 {
	if node.Name == "mpadded" {
		return Length(node.Attrs["width"])
	}
	return 0
}

var geometryAttrs = map[string]bool{
	"depth": true, "height": true, "width": true, "lspace": true,
	"rspace": true, "voffset": true, "displaystyle": true, "scriptlevel": true,
}

// coreKey: a copy's canonical form ignoring declared geometry (heights, widths,
// offsets: what the overstrike copies differ in), for identity across the group.
func coreKey(node *xmltree.Node) string {
	var builder strings.Builder
	writeCoreKey(&builder, node)
	return builder.String()
}

func writeCoreKey(builder *strings.Builder, node *xmltree.Node) {
	builder.WriteString(node.Name)
	builder.WriteByte('(')
	attrs := []string{}
	for name, value := range node.Attrs {
		if !geometryAttrs[name] {
			attrs = append(attrs, name+"="+value)
		}
	}
	slices.Sort(attrs)
	builder.WriteString(strings.Join(attrs, " "))
	builder.WriteByte(')')
	elements := node.Elements()
	if len(elements) == 0 {
		builder.WriteString(strtext.Strip(node.Content()))
	}
	builder.WriteByte('[')
	for _, child := range elements {
		writeCoreKey(builder, child)
		builder.WriteByte(',')
	}
	builder.WriteByte(']')
}

// oneToken: a rendered math text that is a single atom (no top-level space or
// separator), fit to stand under one bold.
func oneToken(text string) bool {
	if text == "" {
		return false
	}
	depth := 0
	quoted, escaped := false, false
	for _, char := range text {
		if escaped {
			escaped = false
			continue
		}
		switch {
		case char == '\\' && !quoted:
			escaped = true
		case quoted:
			if char == '"' {
				quoted = false
			}
		case char == '"':
			quoted = true
		case char == '(' || char == '[':
			depth++
		case char == ')' || char == ']':
			depth--
		case depth == 0 && (char == ' ' || char == ',' || char == ';'):
			return false
		}
	}
	return depth == 0 && !quoted
}

// scriptParts splits a scripted node into its core node and script texts.
func (m *MathWriter) scriptParts(node *xmltree.Node) (*xmltree.Node, string, string, bool) {
	if node.Name != "msub" && node.Name != "msup" && node.Name != "msubsup" {
		return node, "", "", false
	}
	children := node.Elements()
	expected := 1
	if node.Name == "msubsup" {
		expected = 2
	}
	if len(children) == 0 || len(children)-1 != expected {
		return node, "", "", false
	}
	var sub, sup string
	if node.Name != "msup" {
		sub = m.node(children[1])
	}
	if node.Name != "msub" {
		sup = m.node(children[len(children)-1])
	}
	return children[0], sub, sup, true
}

// primeCount: a superscript that is only primes ("prime prime" from one mo, or ′′) as a count.
func primeCount(text string) (int, bool) {
	if text == "" {
		return 0, false
	}
	if count := len(strtext.Fields(text)); count > 0 && strings.TrimSpace(strings.Repeat("prime ", count)) == strings.TrimSpace(text) {
		for _, field := range strtext.Fields(text) {
			if field != "prime" {
				return 0, false
			}
		}
		return count, true
	}
	if strings.Trim(text, "′") == "" {
		return len([]rune(text)), true
	}
	return 0, false
}

// mergeEmptyScripts: a script on an empty base right after its base (papers5/1229:
// \textbf{F$_d$} arrives as an mpadded stack whose chunks are the text "F" and a subscript
// chunk msub(<mrow/>, d)) hangs on the token before it instead of a bare "". Only tokens
// from positioned mpadded chunks (a LuaMML stack) merge: after an ordinary atom, an
// empty-base script is a prescript (2x{}^{14}C) and stays on "".
func mergeEmptyScripts(tokens []string, positioned []bool) []string {
	merged := []string{}
	mergedPositioned := []bool{}
	for index, token := range tokens {
		last := len(merged) - 1
		if positioned[index] && last >= 0 && mergedPositioned[last] && attachableToken(merged[last]) {
			if suffix, ok := emptyScriptSuffix(token); ok {
				merged[last] += suffix
				continue
			}
			if isPrimes(token) {
				merged[last] += token
				continue
			}
		}
		merged = append(merged, token)
		mergedPositioned = append(mergedPositioned, positioned[index])
	}
	return merged
}

// positionedChunk: an mpadded the stack writer placed with a voffset.
func positionedChunk(node *xmltree.Node) bool {
	_, ok := node.Attrs["voffset"]
	return node.Name == "mpadded" && ok
}

func emptyScriptSuffix(token string) (string, bool) {
	if strings.HasPrefix(token, `""`) && len(token) > 2 && (token[2] == '_' || token[2] == '^') {
		return token[2:], true
	}
	return "", false
}

func isPrimes(token string) bool {
	return token != "" && strings.Trim(token, "'") == ""
}

var spaceNames = map[string]bool{"thin": true, "med": true, "thick": true, "quad": true, "wide": true}
