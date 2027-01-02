package assets

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/nativetrace"
)

// A link whose letters the drawing does not have: ocgcolorlinks paints the words of a link as a cut-out of a coloured area (books/0011), and
// MuPDF's drawing of it has the area and its shape alone. Such a link is a place that can be pressed, over the whole drawing, and says the
// words the page prints there.

// pageWords reads the words printed in a place of the ordinary PDF, each page once.
type pageWords struct {
	pdf   string
	pages map[int][]printedLetter
}

// printedLetter is a letter of a page: from left to right, on its line (bp from the page's top-left), its font's size across.
type printedLetter struct {
	text                 string
	left, right, y, size float64
}

// at are the words printed in a rectangle of a page, "" where there are none or the page cannot be read.
func (w *pageWords) at(page int, rect [4]float64) string {
	letters, known := w.pages[page]
	if !known {
		letters = readLetters(w.pdf, page)
		if w.pages == nil {
			w.pages = map[int][]printedLetter{}
		}
		w.pages[page] = letters
	}
	var words strings.Builder
	end := math.Inf(1)
	for _, letter := range letters {
		if middle := (letter.left + letter.right) / 2; middle < rect[0] || middle > rect[2] || letter.y < rect[1] || letter.y > rect[3] {
			continue
		}
		if letter.left-end > float64(wordGap*letter.size) {
			words.WriteString(" ")
		}
		words.WriteString(letter.text)
		end = letter.right
	}
	return strings.Join(strings.Fields(words.String()), " ")
}

// readLetters are the letters mutool's trace has of a page, those that only cut out a shape too.
func readLetters(pdf string, page int) []printedLetter {
	directory := command.Scratch("picture-links-")
	defer func() { _ = os.RemoveAll(directory) }()
	path, err := filepath.Abs(pdf)
	if pdf == "" || err != nil {
		return nil
	}
	output, err := runTool("mutool", directory, "trace", path, strconv.Itoa(page))
	if err != nil || nativetrace.Declared(output) {
		return nil
	}
	document, err := nativetrace.ParseTree(output)
	if err != nil {
		return nil
	}
	return lettersOf(document)
}

func lettersOf(document *nativetrace.Node) []printedLetter {
	letters := []printedLetter{}
	for _, child := range document.Children {
		if !slices.Contains([]string{"fill_text", "stroke_text", "clip_text", "clip_stroke_text"}, child.Name) {
			letters = append(letters, lettersOf(child)...)
			continue
		}
		onPage, placed := traceMatrix(child.Attrs["transform"], 6)
		for _, span := range child.Named("span") {
			font, sized := traceMatrix(span.Attrs["trm"], 4)
			if !placed || !sized {
				continue
			}
			size := math.Hypot(font[0], font[1])
			for _, glyph := range span.Named("g") {
				x, y := onPage.apply(parseNumber(glyph.Attrs["x"]), parseNumber(glyph.Attrs["y"]))
				letters = append(letters, printedLetter{glyph.Attrs["unicode"], x, x + float64(size*parseNumber(glyph.Attrs["adv"])), y, size})
			}
		}
	}
	return letters
}

// traceMatrix is a matrix of so many numbers as the trace writes it.
func traceMatrix(text string, size int) (matrix svgMatrix, ok bool) {
	fields := strings.Fields(text)
	if len(fields) != size {
		return matrix, false
	}
	for index, field := range fields {
		matrix[index] = parseNumber(field)
	}
	return matrix, !slices.ContainsFunc(matrix[:], math.IsNaN)
}

// addLinkAreas gives each link that has no words in the drawing its place, and takes away what was linked for it without any; it returns how
// many links the drawing has more.
func addLinkAreas(root *rxNode, links []pictureCitationLink, words *pageWords) int {
	said, silent := map[string]bool{}, map[string]bool{}
	eachLink(root, func(link *rxNode) bool {
		if strings.TrimSpace(linkWords(link)) != "" {
			said[linkTarget(link)] = true
		} else {
			silent[linkTarget(link)] = true
		}
		return true
	})
	added := 0
	areas := []*rxNode{}
	placed := map[string]bool{}
	for _, link := range links {
		target := "#" + link.target
		if said[target] {
			continue
		}
		name := words.at(link.page, link.printed)
		if name == "" {
			continue
		}
		areas = append(areas, linkArea(link, name))
		placed[target] = true
		if !silent[target] {
			added++
		}
	}
	eachLink(root, func(link *rxNode) bool { return !placed[linkTarget(link)] })
	root.children = append(root.children, areas...)
	return added
}

// linkArea is a link over its place in the drawing. The area is pressed though nothing is painted in it.
func linkArea(link pictureCitationLink, name string) *rxNode {
	number := func(value float64) string { return strconv.FormatFloat(math.Round(value*1000)/1000, 'f', -1, 64) }
	area := &rxNode{kind: "element", name: "rect", attrs: [][2]string{{"x", number(link.rect[0])}, {"y", number(link.rect[1])},
		{"width", number(link.rect[2] - link.rect[0])}, {"height", number(link.rect[3] - link.rect[1])}, {"fill", "none"}, {"pointer-events", "all"}}}
	wrapped := linkElement(link, []*rxNode{area})
	wrapped.attrs = append(wrapped.attrs, [2]string{"aria-label", name})
	return wrapped
}

// eachLink visits the links of a drawing; what a link holds takes its place where keep says no.
func eachLink(node *rxNode, keep func(link *rxNode) bool) {
	children := make([]*rxNode, 0, len(node.children))
	for _, child := range node.children {
		switch {
		case linkTarget(child) == "":
			eachLink(child, keep)
			children = append(children, child)
		case keep(child):
			children = append(children, child)
		default:
			children = append(children, child.children...)
		}
	}
	node.children = children
}
