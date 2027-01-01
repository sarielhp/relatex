package mathexport

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/mathml"
)

// SetInks gives a formula the colours the document records for its parts. They are kept beside the elements while the
// page's projection regroups them, and become CSS at its end (showInks).
func SetInks(root *Node, colors []mathml.Ink) {
	if len(colors) == 0 {
		return
	}
	eachPath(root, func(node *Node, path string) {
		if node.drawsInk() {
			node.ink = mathml.InkAt(colors, path)
		}
	})
}

// SetGrounds gives the cells of a formula's arrays the colours TeX painted behind them.
func SetGrounds(root *Node, grounds []mathml.Ink) {
	colors := map[string]string{}
	for _, ground := range grounds {
		colors[ground.Path] = ground.Color
	}
	if len(colors) > 0 {
		eachPath(root, func(node *Node, path string) { node.ground = colors[path] })
	}
}

// grounded is whether an element stands in a painted cell, where no ink is hidden.
func (n *Node) grounded() bool {
	for ; n != nil; n = n.Parent {
		if n.ground != "" {
			return true
		}
	}
	return false
}

func (n *Node) drawsInk() bool {
	text := ""
	if len(n.Elements()) == 0 {
		text = tokenString(n)
	}
	return mathml.DrawsInk(n.Name, text, n.Has("mathbackground"))
}

// eachPath visits a formula's elements in document order, each with its path (mathml.VisitPaths).
func eachPath(root *Node, visit func(node *Node, path string)) {
	mathml.VisitPaths(root, func(node *Node) string { return node.Name }, visit)
}

// showInks writes a projected formula's colours as CSS, each on the outermost element whose ink has it alone; show gives
// the CSS value, "" for a colour that is not shown. A rule paints its box, so it takes the colour as its background.
func showInks(root *Node, show func(ink string) string) {
	inks, nodes := []mathml.Ink{}, map[string]*Node{}
	eachPath(root, func(node *Node, path string) {
		if node.ink == "" {
			return
		}
		if show(node.ink) == "" && !node.grounded() {
			node.ink = mathml.InkBlack
		}
		if node.Name == "mspace" && node.ink != mathml.InkBlack {
			appendStyle(node, "background-color:currentColor")
		}
		inks = append(inks, mathml.Ink{Path: path, Color: node.ink})
	})
	hoisted := mathml.HoistInks(inks)
	grounds := paintGrounds(root, hoisted)
	eachPath(root, func(node *Node, path string) { nodes[path] = node })
	for _, ink := range hoisted {
		switch {
		case grounds[ink.Path]:
		case onGround(grounds, ink.Path):
			appendStyle(nodes[ink.Path], "color:"+ink.Color)
		default:
			appendStyle(nodes[ink.Path], "color:"+show(ink.Color))
		}
	}
}

// paintGrounds writes the colours behind an array's cells, by the cells' paths. The ground is the same in every theme of the page, so the
// ink on it is the printed one too, black included, and not the theme's.
func paintGrounds(root *Node, inks []mathml.Ink) map[string]bool {
	painted := map[string]bool{}
	eachPath(root, func(node *Node, path string) {
		if node.ground != "" {
			painted[path] = true
			appendStyle(node, "background-color:"+node.ground+";color:"+mathml.InkAt(inks, path))
		}
	})
	return painted
}

func onGround(grounds map[string]bool, path string) bool {
	for cell := range grounds {
		if strings.HasPrefix(path, cell+"/") {
			return true
		}
	}
	return false
}

// join writes the text of the next element into this one: the page shows the two as one word or number.
func (n *Node) join(next *Node) {
	n.SetText(tokenString(n) + tokenString(next))
	n.joined = append(append(n.joined, next.ink), next.joined...)
}

// OneInkPerToken makes black the words and numbers of several colours that the page writes as one token (rank, 0.5, a
// word of \text TeX kerned): one token has one colour, and a coloured formula is read as the black one is. mixed is
// whether there was any. base is the document's text size, as FitToPage takes it.
func OneInkPerToken(source string, colors []mathml.Ink, base int64) (inks []mathml.Ink, mixed bool) {
	root := ParsePaper(source)
	drawing := []string{}
	eachPath(root, func(node *Node, path string) {
		if node.drawsInk() {
			node.ink, drawing = path, append(drawing, path)
		}
	})
	FitToPage(root, base)
	projected, _ := projectFormulaMeanings(root, "", "", nil, nil, meaningPass{})
	black := mixedTokens(projected, colors)
	if len(black) == 0 {
		return colors, false
	}
	inks = make([]mathml.Ink, len(drawing))
	for index, path := range drawing {
		inks[index] = mathml.Ink{Path: path, Color: mathml.InkAt(colors, path)}
		if black[path] {
			inks[index].Color = mathml.InkBlack
		}
	}
	return mathml.HoistInks(inks), true
}

// mixedTokens are the paths, in the document's formula, of the parts the projected page joins into one token although
// their colours differ.
func mixedTokens(projected *Node, colors []mathml.Ink) map[string]bool {
	mixed := map[string]bool{}
	eachPath(projected, func(node *Node, _ string) {
		differs := func(path string) bool { return mathml.InkAt(colors, path) != mathml.InkAt(colors, node.ink) }
		if !slices.ContainsFunc(node.joined, differs) {
			return
		}
		for _, path := range append(node.joined, node.ink) {
			mixed[path] = true
		}
	})
	return mixed
}

// CutInk separates a part's colour (showInks) from the rest of its style.
func CutInk(style string) (rest, ink string) {
	kept := []string{}
	for declaration := range strings.SplitSeq(style, ";") {
		if value, ok := strings.CutPrefix(declaration, "color:"); ok {
			ink = value
			continue
		}
		kept = append(kept, declaration)
	}
	return strings.Join(kept, ";"), ink
}
