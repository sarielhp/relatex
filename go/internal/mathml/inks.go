package mathml

import (
	"slices"
	"strconv"
	"strings"
)

// The colours of a formula's parts. The collector writes a coloured formula twice: plain, which every reader of the
// formula's content reads, and with mathcolor (event schema: math, colored). The document keeps the plain MathML and
// the colours beside it, each on the outermost element whose ink has that colour alone.

// InkBlack is TeX's own ink, which an element without a colour has.
const InkBlack = "#000000"

// Ink is the colour (#rrggbb) of the element at a path (/math/mrow[1]/mi[2]).
type Ink struct {
	Path, Color string
}

// inkDrawers are the elements that draw a line of their own beside their children's ink.
var inkDrawers = []string{"mfrac", "msqrt", "mroot", StrikeElement}

// DrawsInk is whether an element puts ink of its own on the page: a token with visible text, a fraction's or a
// radical's line, the strokes of a struck part, or a rule (an mspace with a background).
func DrawsInk(name, text string, background bool) bool {
	switch {
	case name == "mspace":
		return background
	case slices.Contains(inkDrawers, name):
		return true
	case !slices.Contains([]string{"mi", "mo", "mn", "mtext", "ms"}, name):
		return false
	}
	return strings.TrimSpace(strings.ReplaceAll(text, "\u00a0", " ")) != ""
}

// HoistInks gives each colour to the outermost element whose ink has it alone. The inks are those of every element that
// draws, in document order; an element is black unless it or an element around it is in the result.
func HoistInks(inks []Ink) []Ink {
	common, own := map[string]string{}, map[string]string{}
	for _, ink := range inks {
		own[ink.Path] = ink.Color
		for _, path := range ancestry(ink.Path) {
			if found, seen := common[path]; !seen {
				common[path] = ink.Color
			} else if found != ink.Color {
				common[path] = ""
			}
		}
	}
	result, shown := []Ink{}, map[string]string{}
	for _, ink := range inks {
		inherited := InkBlack
		for _, path := range ancestry(ink.Path) {
			if color, done := shown[path]; done {
				inherited = color
				continue
			}
			color := common[path]
			if color == "" {
				color = own[path]
			}
			if color != "" && color != inherited {
				result, inherited = append(result, Ink{Path: path, Color: color}), color
			}
			shown[path] = inherited
		}
	}
	return result
}

// ancestry is a path's elements from the root to the element itself.
func ancestry(path string) []string {
	paths := []string{}
	for index := 1; index < len(path); index++ {
		if path[index] == '/' {
			paths = append(paths, path[:index])
		}
	}
	return append(paths, path)
}

// InkToken is an element that draws, with the text that tells it from its neighbours.
type InkToken struct {
	Ink
	Key string
	// Element is the element itself.
	Element *Node
}

// InkTokens are the elements of a formula that draw, in document order, each with the colour mathcolor gives it.
func InkTokens(root *Node) []InkToken {
	tokens := []InkToken{}
	var walk func(node *Node, path, color string)
	walk = func(node *Node, path, color string) {
		if own := node.Attr("mathcolor"); own != "" {
			color = own
		}
		var text strings.Builder
		node.writeText(&text)
		if DrawsInk(node.Name, text.String(), node.Attr("mathbackground") != "") {
			key := text.String()
			if len(node.Elements()) > 0 || node.Name == "mspace" {
				key = "<" + node.Name
			}
			tokens = append(tokens, InkToken{Ink: Ink{Path: path, Color: color}, Key: key, Element: node})
		}
		counts := map[string]int{}
		for _, child := range node.Elements() {
			counts[child.Name]++
			walk(child, path+"/"+child.Name+"["+strconv.Itoa(counts[child.Name])+"]", color)
		}
	}
	walk(root, "/"+root.Name, InkBlack)
	return tokens
}

// CarryInks gives the drawing elements of a formula the colours of the elements they were made from: the document
// builder drops an equation number and writes what TeX sets in parts as one character or element (Rewrite). Elements
// before and after a change it does not know are matched by their text; those between take the colour the changed part
// had. A character made of parts of several colours, and such a part, are black (complete is then false).
func CarryInks(from, to []InkToken) (inks []Ink, complete bool) {
	inks = make([]Ink, len(to))
	for index, token := range to {
		inks[index] = Ink{Path: token.Path, Color: InkBlack}
	}
	atoms, complete := inkAtoms(from, to), true
	paint := func(atom inkAtom, tokens []InkToken) {
		color, single := oneColor(tokens)
		inks[atom.index].Color, complete = color, complete && single
	}
	start, first := 0, 0
	for ; first < len(atoms); first++ {
		size := atoms[first].starting(from[start:])
		if size == 0 {
			break
		}
		paint(atoms[first], from[start:start+size])
		start += size
	}
	end, last := len(from), len(atoms)
	for ; last > first; last-- {
		size := atoms[last-1].ending(from[start:end])
		if size == 0 {
			break
		}
		paint(atoms[last-1], from[end-size:end])
		end -= size
	}
	if start == end {
		return inks, complete
	}
	between, single := oneColor(from[start:end])
	for _, atom := range atoms[first:last] {
		inks[atom.index].Color = between
	}
	return inks, complete && single
}

// oneColor is the colour of tokens that have the same, else black.
func oneColor(tokens []InkToken) (color string, single bool) {
	if slices.ContainsFunc(tokens, func(token InkToken) bool { return token.Color != tokens[0].Color }) {
		return InkBlack, false
	}
	return tokens[0].Color, true
}

// inkAtom is an element of the document's formula, at index among those that draw, with the texts of the parts the
// collector may have written it in.
type inkAtom struct {
	index    int
	readings [][]string
}

func (a inkAtom) starting(tokens []InkToken) int {
	for _, parts := range a.readings {
		if len(parts) <= len(tokens) && sameKeys(tokens[:len(parts)], parts) {
			return len(parts)
		}
	}
	return 0
}

func (a inkAtom) ending(tokens []InkToken) int {
	for _, parts := range a.readings {
		if len(parts) <= len(tokens) && sameKeys(tokens[len(tokens)-len(parts):], parts) {
			return len(parts)
		}
	}
	return 0
}

func sameKeys(tokens []InkToken, keys []string) bool {
	return slices.EqualFunc(tokens, keys, func(token InkToken, key string) bool { return token.Key == key })
}

// inkAtoms are the elements of to in the order the collector wrote them: it draws a root's index before the radical
// and what is under it, unless its own formula has roots.
func inkAtoms(from, to []InkToken) []inkAtom {
	const root = "<mroot"
	built := !slices.ContainsFunc(from, func(token InkToken) bool { return token.Key == root })
	atoms := make([]inkAtom, 0, len(to))
	var read func(index, end int)
	read = func(index, end int) {
		for index < end {
			if !built || to[index].Key != root {
				atoms = append(atoms, inkAtom{index, partsOf(to[index].Key)})
				index++
				continue
			}
			after := index + 1
			for after < end && strings.HasPrefix(to[after].Path, to[index].Path+"/") {
				after++
			}
			degree := after
			for degree > index+1 && childStep(to[degree-1].Path, to[index].Path) != childStep(to[index+1].Path, to[index].Path) {
				degree--
			}
			read(degree, after)
			atoms = append(atoms, inkAtom{index, [][]string{{"<msqrt"}}})
			read(index+1, degree)
			index = after
		}
	}
	read(0, len(to))
	return atoms
}

// childStep is the child of the element at root that path leads through.
func childStep(path, root string) string {
	step, _, _ := strings.Cut(path[len(root)+1:], "/")
	return step
}

// partsOf are the readings of a character: itself, and the parts the collapses of Rewrite join.
func partsOf(key string) [][]string {
	readings := [][]string{{key}}
	if parts := inkParts[key]; parts != nil {
		readings = append(readings, parts)
	}
	for _, relation := range StruckSigns(key) {
		for _, parts := range partsOf(relation) {
			readings = append(readings, append([]string{solidus}, parts...))
		}
	}
	return readings
}

var inkParts = map[string][]string{"∉": {"/", "∈"}, "⊨": {"|", "="}, "⋈": {"▷", "◁"}, "ℏ": {"¯", "ℎ"}}

// InkAt is the colour of the element at a path: that of the innermost element around it with one, else black.
func InkAt(inks []Ink, path string) string {
	color, depth := InkBlack, 0
	for _, ink := range inks {
		if len(ink.Path) > depth && (path == ink.Path || strings.HasPrefix(path, ink.Path+"/")) {
			color, depth = ink.Color, len(ink.Path)
		}
	}
	return color
}
