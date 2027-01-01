// Package panels holds the Typst writer's subfigure and minipage panels (decision 204): the rows of images at their
// recorded widths, their subcaptions, and the two grids that set them.
package panels

import "github.com/sarielhp/relatex/internal/typstsource/pagesetup"

// Facts are the old writer's document facts the panels unit reads, and the two width caches it owns. The caller
// fills them from the exporter; a nil cache pointer recomputes the value without storing it.
type Facts struct {
	// CellWidthPt is the width of the cell the float's parts are written in, 0 when they have the whole float.
	CellWidthPt float64
	// Bibliography reports whether the node is a bibliography item.
	Bibliography func(id string) bool
	// HeadSkip is the characters of a paragraph's text a theorem's head takes (the head opens a list's first item),
	// read when asked: a theorem inside the float records its head while the float is written.
	HeadSkip func(id string) int
	// Heading reports whether the node is a heading paragraph.
	Heading func(id string) bool
	// Page is the document's page setup.
	Page pagesetup.PageSetup
	// ParentID is the id of the node's parent, if it has one.
	ParentID func(id string) (string, bool)
}

func (f *Facts) inBibliography(id string) bool {
	if f.Bibliography == nil {
		return false
	}
	return f.Bibliography(id)
}

func (f *Facts) isHeading(id string) bool {
	if f.Heading == nil {
		return false
	}
	return f.Heading(id)
}
