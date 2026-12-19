package pdfpaint

import "strings"

// WhiteGlyph is a glyph and its baseline origin in bp from the top left.
// An image, a path or even an earlier dark text run could be the ground behind
// white text. Only the initial uninterrupted white runs prove bare paper. Keep
// this witness in memory during conversion, out of the document's paint proof.
type WhiteGlyph struct {
	Text string
	X, Y float64
}

type whitePrefix struct {
	pages map[int64][]WhiteGlyph
	page  int64
}

func (p *whitePrefix) visit(name string, attrs map[string]string, open []*node) {
	if name == "page" {
		p.page = toInt(attrs["number"])
		return
	}
	if p.page <= 0 {
		return
	}
	switch name {
	case "set_default_colorspaces", "span":
		return
	case "group":
		if len(open) > 0 && open[len(open)-1].Name == "page" && tryGroup(attrs, open[len(open)-1].Attrs) {
			return
		}
	case "fill_text":
		ink, ok := InkHex(attrs["colorspace"], strings.Fields(attrs["color"]))
		if ok && ink == paperWhite && alphaValue(attrs) == 1 {
			return
		}
	case "g":
		if glyphRun(open) && open[len(open)-2].Name == "fill_text" && attrs["unicode"] != "" {
			matrix := numbers(open[len(open)-2].Attrs["transform"])
			if len(matrix) != 6 {
				break
			}
			point, ok := runGlyphPoint(&opacityRun{matrix: matrix}, attrs)
			if !ok {
				break
			}
			if p.pages == nil {
				p.pages = make(map[int64][]WhiteGlyph)
			}
			// runGlyphPoint measures up from the supplied height (here zero).
			p.pages[p.page] = append(p.pages[p.page], WhiteGlyph{attrs["unicode"], point[0], -point[1]})
			return
		}
	}
	p.page = 0
}
