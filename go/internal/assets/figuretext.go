package assets

import (
	"bytes"
	"strings"

	"github.com/sarielhp/relatex/internal/nativetrace"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// unreadableText is a glyph outline whose text no reader can name, as mutool's SVG of a page writes it.
var unreadableText = []byte("data-text=\"\ufffd\"")

// drawnFigure is a figure page's SVG in which the glyphs that draw (picture mode's line and circle segments, a Feynman
// diagram's arrows, papers5/1457) hold an empty text. trace gives mutool's trace of the page, asked for only when the SVG
// has a glyph without a readable character; a page it does not pair with the SVG stays as it is.
func drawnFigure(svg []byte, trace func() []byte) []byte {
	if !bytes.Contains(svg, unreadableText) {
		return svg
	}
	document, err := nativetrace.ParseTree(xmltree.Characters(trace()))
	if err != nil {
		return svg
	}
	pages := document.Descendants("page")
	if len(pages) != 1 {
		return svg
	}
	root := parseREXML(string(svg))
	uses, traced := paintedUses(root, nil), tracedGlyphs(pages[0])
	if len(uses) != len(traced) {
		return svg
	}
	for index, use := range uses {
		if drawingFont(traced[index].font) {
			use.setAttribute("data-text", "")
		}
	}
	var out strings.Builder
	root.write(&out)
	return []byte(out.String())
}
