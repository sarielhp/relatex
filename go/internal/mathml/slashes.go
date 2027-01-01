package mathml

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Negations of signs that have no negated character of their own. \not prints a slash without width, so it stands on the
// sign after it; as an operator of its own a browser draws it on the sign before. The slash and the sign it strikes are
// therefore one token: the negated character where Unicode has one, else the sign with a combining slash.

// struckSigns are the negated characters of signs TeX prints with another character than the one Unicode negates.
var struckSigns = map[string]string{"|": "∤", "‖": "∦"}

// Struck is a sign with the slash of \not through it.
func Struck(sign string) string {
	if struck, ok := struckSigns[sign]; ok {
		return struck
	}
	return norm.NFC.String(sign + solidus)
}

// StruckSigns are the signs a character with a slash through it may have been printed with, none when it has none.
func StruckSigns(text string) []string {
	if len(text) < 2 { // a plain letter, by far the most
		return nil
	}
	sign, struck := strings.CutSuffix(norm.NFD.String(text), solidus)
	if !struck || sign == "" {
		return nil
	}
	signs := []string{norm.NFC.String(sign)}
	for printed, character := range struckSigns {
		if character == text {
			signs = append(signs, printed)
		}
	}
	return signs
}

// relationSigns are the blocks of Unicode's relations and arrows. The slash negates one of these; through any other sign (∂, a letter,
// an operator) it makes another symbol.
var relationSigns = &unicode.RangeTable{
	R16: []unicode.Range16{{Lo: '<', Hi: '>', Stride: 1}, {Lo: '|', Hi: '|', Stride: 1}, {Lo: '~', Hi: '~', Stride: 1}, {Lo: '‖', Hi: '‖', Stride: 1},
		{Lo: '←', Hi: '⇿', Stride: 1}, {Lo: '∈', Hi: '∍', Stride: 1}, {Lo: '∝', Hi: '∝', Stride: 1}, {Lo: '∣', Hi: '∦', Stride: 1},
		{Lo: '∼', Hi: '∿', Stride: 1}, {Lo: '≁', Hi: '⊋', Stride: 1}, {Lo: '⊏', Hi: '⊒', Stride: 1}, {Lo: '⊢', Hi: '⊣', Stride: 1},
		{Lo: '⊥', Hi: '⊸', Stride: 1}, {Lo: '⋈', Hi: '⋈', Stride: 1}, {Lo: '⋍', Hi: '⋍', Stride: 1}, {Lo: '⋐', Hi: '⋑', Stride: 1},
		{Lo: '⋔', Hi: '⋭', Stride: 1}, {Lo: '⋲', Hi: '⋿', Stride: 1}, {Lo: '⟂', Hi: '⟂', Stride: 1}, {Lo: '⟰', Hi: '⟿', Stride: 1},
		{Lo: '⤀', Hi: '⥿', Stride: 1}, {Lo: '⩦', Hi: '⫰', Stride: 1}},
	LatinOffset: 3,
}

// IsRelation is whether a sign is a relation or an arrow.
func IsRelation(sign string) bool {
	character, _ := utf8.DecodeRuneInString(sign)
	return unicode.Is(relationSigns, character)
}

// slashReach is how far from the slash TeX may set the sign it strikes, in em: the slash's own ink ends there.
const slashReach = 0.64

// joinSlashes writes the slash of \not and the sign after it as one token.
func joinSlashes(source string) string {
	if !strings.Contains(source, ">"+solidus+"</m") && !(strings.Contains(source, ">/</m") && strings.Contains(source, `lspace="-`)) {
		return source
	}
	roots, err := parse(source)
	if err != nil || len(roots) != 1 || !joinSlashesIn(roots[0]) {
		return source
	}
	var builder strings.Builder
	writeNode(&builder, roots[0])
	return builder.String()
}

func joinSlashesIn(row *Node) bool {
	joined := false
	if slices.Contains([]string{"math", "mrow", "mstyle", "mpadded", "mtd", "msqrt"}, row.Name) {
		for index := 0; index < len(row.Children); index++ {
			if slash := loneSlash(row.Children[index]); slash != nil {
				joined = joinSlash(row, index, slash) || joined
			} else {
				joined = joinOverprinted(row, index) || joined
			}
		}
	}
	for _, child := range row.Elements() {
		joined = joinSlashesIn(child) || joined
	}
	return joined
}

// joinSlash puts the slash that is all of row's child at index on the sign after it, and drops the spaces that moved the
// sign under the slash.
func joinSlash(row *Node, index int, slash *Node) bool {
	next, moved := index+1, emLength(slash.Attr("rspace"))
	for ; next < len(row.Children) && isSpace(row.Children[next]); next++ {
		moved += emLength(row.Children[next].Attr("width"))
	}
	if next == len(row.Children) {
		return false
	}
	sign := firstSign(row.Children[next])
	if sign == nil {
		return false
	}
	if sign.Name == "mo" {
		moved += emLength(sign.Attr("lspace"))
	}
	if moved < -slashReach || moved > slashReach {
		return false
	}
	before := slash.Attr("lspace")
	if slash.Name == "mi" { // breqn: a relation in a group of its own, its spaces around it
		before = "0"
		sign.setSpace("rspace", before)
	}
	kept := spaceBefore(row, sign, before)
	sign.Children = []*Node{{Text: Struck(sign.string()), text: true}}
	row.Children = slices.Replace(row.Children, index, next, kept...)
	return true
}

// joinOverprinted writes the slash and the sign of \slashed (slashed.sty) as one token: a box with a slash alone, and after it
// a box without width whose sign TeX moved back to the middle of the first.
func joinOverprinted(row *Node, index int) bool {
	if index+1 >= len(row.Children) {
		return false
	}
	box, over := row.Children[index], row.Children[index+1]
	slash := onlyToken(box)
	if slash == nil || slash.string() != "/" && slash.string() != solidus {
		return false
	}
	sign, back := onlyToken(over), overBox(over)
	width := emLength(box.Attr("width"))
	if sign == nil || back == nil || firstSign(sign) == nil || box.Name != "mpadded" || width <= 0 || over.Name != "mpadded" || emLength(over.Attr("width")) != 0 {
		return false
	}
	middle := emLength(back.Attr("lspace")) + float64(emLength(back.Elements()[0].Attr("width"))/2)
	if math.Abs(middle+float64(width/2)) > float64(overprintMiss*width) {
		return false
	}
	sign.Children = []*Node{{Text: Struck(sign.string()), text: true}}
	row.Children = slices.Replace(row.Children, index, index+2, sign)
	return true
}

// overprintMiss is how far the middle of the sign's box may lie from the slash's, in parts of its width: TeX rounds the script sizes.
const overprintMiss = 0.1

// overBox is the box in a chain of boxes that TeX moved back over what stands before.
func overBox(node *Node) *Node {
	for len(node.Elements()) == 1 {
		if node.Name == "mpadded" && emLength(node.Attr("lspace")) < 0 {
			return node
		}
		node = node.Elements()[0]
	}
	return nil
}

// onlyToken is the one token an element holds in its boxes.
func onlyToken(node *Node) *Node {
	for slices.Contains([]string{"mrow", "mstyle", "mpadded"}, node.Name) {
		children := node.Elements()
		if len(children) != 1 {
			return nil
		}
		node = children[0]
	}
	if len(node.Elements()) > 0 {
		return nil
	}
	return node
}

// spaceBefore gives a sign the space before its slash: an operator as its own, a letter as an element before it.
func spaceBefore(row, sign *Node, space string) []*Node {
	if sign.Name == "mo" {
		sign.setSpace("lspace", cmp.Or(space, "0"))
		return nil
	}
	if emLength(space) == 0 {
		return nil
	}
	return []*Node{{Name: "mspace", Namespace: row.Namespace, Attrs: []Attribute{{Name: "width", Value: space}}}}
}

// loneSlash is the slash of \not when it is all an element without width of its own holds.
func loneSlash(node *Node) *Node {
	switch {
	case (node.Name == "mo" || node.Name == "mi") && node.string() == solidus:
		return node
	case node.Name == "mrow", node.Name == "mstyle", node.Name == "mpadded" && node.Attr("width") != "" && emLength(node.Attr("width")) == 0:
		if children := node.Elements(); len(children) == 1 {
			return loneSlash(children[0])
		}
	}
	return nil
}

// firstSign is the first token of an element when it is one character that TeX sets where the element starts.
func firstSign(node *Node) *Node {
	switch node.Name {
	case "mi", "mo", "mn":
		text := node.string()
		if utf8.RuneCountInString(norm.NFC.String(text)) != 1 || text == solidus || strings.TrimSpace(text) == "" {
			return nil
		}
		return node
	case "mpadded":
		if emLength(node.Attr("lspace")) != 0 || emLength(node.Attr("voffset")) != 0 {
			return nil
		}
	case "mrow", "mstyle", "msub", "msup", "msubsup":
	default:
		return nil
	}
	if children := node.Elements(); len(children) > 0 {
		return firstSign(children[0])
	}
	return nil
}

func isSpace(node *Node) bool {
	return node.Name == "mspace" && node.Attr("mathbackground") == "" && strings.HasSuffix(node.Attr("width"), "em")
}

// emLength is a length of the collector in em, or in points for one in points: callers compare the latter with 0 alone.
func emLength(value string) float64 {
	number, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSuffix(value, "em"), "pt"), 64)
	if err != nil {
		return 0
	}
	return number
}

func (n *Node) string() string {
	var text strings.Builder
	n.writeText(&text)
	return text.String()
}

// setSpace writes a space of an operator.
func (n *Node) setSpace(name, value string) {
	if n.Name != "mo" {
		return
	}
	for index := range n.Attrs {
		if n.Attrs[index].Prefix == "" && n.Attrs[index].Name == name {
			n.Attrs[index].Value = value
			return
		}
	}
	n.Attrs = append([]Attribute{{Name: name, Value: value}}, n.Attrs...)
}

// ReadSlashes are the characters with a slash through them in a formula, in the form the document exports, and the number of
// slashes that strike nothing.
func ReadSlashes(source string) ([]string, int, error) {
	var struck []string
	alone := 0
	roots, err := parse(Rewrite(source))
	if err != nil {
		return nil, 0, err
	}
	var walk func(node *Node)
	walk = func(node *Node) {
		children := node.Elements()
		for _, child := range children {
			walk(child)
		}
		if len(children) > 0 {
			return
		}
		switch text := node.string(); {
		case text == solidus:
			alone++
		case len(StruckSigns(text)) > 0:
			struck = append(struck, text)
		}
	}
	for _, root := range roots {
		walk(root)
	}
	return struck, alone, nil
}

// StrikeOverlaid writes the slash through the signs of the overlay accents, of which LuaMML writes the sign alone (<munder>
// with one child): unicode-math sets \not that way where its font has no negated sign. An accent over nothing, which
// \centernot sets, becomes the slash alone, for the sign after it (joinSlashes). The second result is false when the formula has no
// such accent; one over more than a sign stays. The caller knows from the printed page whether the accents are slashes.
func StrikeOverlaid(source string) (string, bool) {
	found := false
	roots, err := parse(source)
	if err != nil {
		return source, false
	}
	var walk func(node *Node)
	walk = func(node *Node) {
		if node.Name == "munder" && len(node.Elements()) == 1 {
			found = true
			strikeOverlaid(node)
			return
		}
		for _, child := range node.Elements() {
			walk(child)
		}
	}
	var builder strings.Builder
	for _, root := range roots {
		walk(root)
		writeNode(&builder, root)
	}
	return builder.String(), found
}

// SlashSide is the sign a plain slash is printed on: none, the one TeX ships after it, or the one before.
type SlashSide int

// The sides of a plain slash.
const (
	SlashBeside SlashSide = iota
	SlashOnNext
	SlashOnPrevious
)

// StrikeMoved writes a plain slash and the sign it is printed on as one token: negative space moves one to the other
// (/\!\!\!E, E\!\!\!/), or a box without width holds the slash (\rlap{/}D). sides says of each slash of the formula, in the
// order TeX ships them, on which sign the printed page has it: a kern may also only tighten a/b.
// Nothing changes when the formula has another number of slashes.
func StrikeMoved(source string, sides []SlashSide) (string, bool) {
	roots, err := parse(source)
	if err != nil {
		return source, false
	}
	tokens, count := []*Node{}, 0
	struck := map[int]SlashSide{}
	for _, root := range roots {
		for _, token := range shippedTokens(root) {
			slashes := strings.Count(token.string(), "/")
			if token.string() == "/" && count < len(sides) {
				struck[len(tokens)] = sides[count]
			}
			tokens, count = append(tokens, token), count+slashes
		}
	}
	if count != len(sides) {
		return source, false
	}
	found := false
	for _, root := range roots {
		joinSlashesIn(root) // \slashed has a form of its own
	}
	for _, at := range slices.Sorted(maps.Keys(struck)) {
		for _, root := range roots {
			found = strikeMoved(root, tokens, at, struck[at]) || found
		}
	}
	var builder strings.Builder
	for _, root := range roots {
		writeNode(&builder, root)
	}
	return builder.String(), found
}

// strikeMoved joins the slash among the tokens at a place with the sign on one side of it. A sign in a box without width stays: the
// slash has the width of both.
func strikeMoved(root *Node, tokens []*Node, at int, side SlashSide) bool {
	row, slash := rowWith(root, tokens[at])
	if side == SlashBeside || row == nil {
		return false
	}
	next, step, moved := at, map[SlashSide]int{SlashOnNext: 1, SlashOnPrevious: -1}[side], 0.0
	for next += step; next >= 0 && next < len(tokens) && isSpace(tokens[next]) && slices.Contains(row.Children, tokens[next]); next += step {
		moved += emLength(tokens[next].Attr("width"))
	}
	if next < 0 || next >= len(tokens) || firstSign(tokens[next]) == nil || slices.ContainsFunc(pathTo(root, tokens[next]), noWidth) {
		return false
	}
	kept, sign := []*Node{}, tokens[next]
	boxed := slices.ContainsFunc(pathTo(slash, tokens[at]), noWidth)
	if !boxed && moved >= 0 {
		return false
	}
	if !boxed && side == SlashOnNext {
		kept = spaceBefore(row, sign, tokens[at].Attr("lspace"))
	}
	between := tokens[min(at, next)+1 : max(at, next)]
	index := slices.Index(row.Children, slash)
	row.Children = slices.Replace(row.Children, index, index+1, kept...)
	row.Children = slices.DeleteFunc(row.Children, func(child *Node) bool { return slices.Contains(between, child) })
	sign.Children = []*Node{{Text: Struck(sign.string()), text: true}}
	return true
}

func noWidth(node *Node) bool {
	return node.Name == "mpadded" && node.Attr("width") != "" && emLength(node.Attr("width")) == 0
}

// rowWith is the row that holds a token, itself or in boxes that hold nothing else, and its child there; nil when that is no row.
func rowWith(root, token *Node) (row, child *Node) {
	path := pathTo(root, token)
	for at := len(path) - 2; at >= 0; at-- {
		row, child = path[at], path[at+1]
		if !slices.Contains([]string{"math", "mrow", "mstyle", "mpadded", "mtd"}, row.Name) {
			return nil, nil
		}
		if len(row.Elements()) > 1 {
			return row, child
		}
	}
	return nil, nil
}

// pathTo are the elements from node to one in it, both included, nil when it is not there.
func pathTo(node, wanted *Node) []*Node {
	if node == wanted {
		return []*Node{node}
	}
	for _, child := range node.Elements() {
		if path := pathTo(child, wanted); path != nil {
			return append([]*Node{node}, path...)
		}
	}
	return nil
}

func strikeOverlaid(accent *Node) {
	base := accent.Elements()[0]
	text, spaces := solidus, []Attribute{{Name: "lspace", Value: "0"}, {Name: "rspace", Value: "0"}}
	if len(base.Children) > 0 {
		sign := firstSign(base)
		if sign != base {
			return
		}
		text = Struck(base.string())
	}
	if base.Name == "mi" && base.Attr("mathvariant") != "normal" {
		accent.Name, accent.Attrs = base.Name, base.Attrs
	} else {
		accent.Name, accent.Attrs = "mo", spaces
		if color := base.Attr("mathcolor"); color != "" {
			accent.Attrs = append(accent.Attrs, Attribute{Name: "mathcolor", Value: color})
		}
	}
	accent.Children = []*Node{{Text: text, text: true}}
}

// FormulaText is the text of a formula, its signs in the order they are written.
func FormulaText(source string) string {
	roots, err := parse(source)
	if err != nil {
		return ""
	}
	var text strings.Builder
	for _, root := range roots {
		root.writeText(&text)
	}
	return strings.TrimSpace(text.String())
}
