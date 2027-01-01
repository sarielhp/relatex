package pdfpaint

import (
	"maps"
	"strings"
)

// lineInks are the inks of the glyphs of LaTeX's line fonts, by page in paint order: the strokes of \cancel, whose
// colour (\CancelColor) no formula record has. Like the white prefix it is a witness in memory, not a part of the
// document's paint proof.
type lineInks struct {
	pages map[int64][]string
	page  int64
	// font is whether the open span's font is a line font.
	font bool
}

func (l *lineInks) visit(name string, attrs map[string]string, open []*node) {
	switch name {
	case "page":
		l.page = toInt(attrs["number"])
	case "span":
		l.font = IsLineFont(attrs["font"])
	case "g":
		if !l.font || !glyphRun(open) {
			return
		}
		run := open[len(open)-2]
		ink, read := InkHex(run.Attrs["colorspace"], strings.Fields(run.Attrs["color"]))
		switch {
		case !read || run.Name != "fill_text" || alphaValue(run.Attrs) != 1:
			ink = "" // painted, in no colour that a page could show
		case ink == "":
			ink = "#000000"
		}
		if l.pages == nil {
			l.pages = map[int64][]string{}
		}
		l.pages[l.page] = append(l.pages[l.page], ink)
	}
}

// merge adds the pages of another run of the trace.
func (l *lineInks) merge(other *lineInks) {
	if l.pages == nil {
		l.pages = map[int64][]string{}
	}
	maps.Copy(l.pages, other.pages)
}

// IsLineFont is whether a font, by TeX's name or by the PDF's, is one of the fonts of LaTeX's slanted lines.
func IsLineFont(name string) bool {
	if _, bare, subset := strings.Cut(name, "+"); subset {
		name = bare
	}
	name = strings.ToLower(name)
	return name == "line10" || name == "linew10"
}
