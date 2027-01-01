package contrast

import (
	"math"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Paper is the PDF's page behind text outside a table: white.
const Paper = "#ffffff"

// HiddenRatio is the contrast below which an ink is invisible on the paper in the PDF (1.1:1).
const HiddenRatio = 1.1

// HiddenOf are the inks the author hid (accessibility plan §8.1, phase 1b decision 1): an ink
// invisible on the PDF's paper and of the paper's colour (paperLike, decision 113), used only outside
// tables, beamer blocks and headings, where nothing
// paints a background behind it (a table cell or a block may: white on a dark cell reads; a heading
// in white is a beamer frame title on its painted bar, decision 095). Text on an author's fill
// (decision 099) is painted too: its uses there are never hidden. The light theme
// keeps such text invisible, as the PDF shows it, adjusts no hidden ink and marks its text
// aria-hidden; the dark theme hides it too.
func HiddenOf(doc *paperdoc.Document) map[string]bool {
	hidden := map[string]bool{}
	if doc == nil {
		return hidden
	}
	paper, _ := Parse(Paper)
	inTables := tableInks(doc)
	inBlocks := blockInks(doc)
	for color := range headingInks(doc) {
		inBlocks[color] = true
	}
	for color, kinds := range InksOf(doc) {
		if len(PageKinds(kinds)) == 0 {
			continue // set only on fills (decision 099): painted, so it reads
		}
		if ink, ok := Parse(color); ok && !inTables[color] && !inBlocks[color] && Ratio(ink, paper) < HiddenRatio && paperLike(ink) {
			hidden[color] = true
		}
	}
	return hidden
}

// tableInks are the inks of text set in a table cell.
func tableInks(doc *paperdoc.Document) map[string]bool {
	found := map[string]bool{}
	for _, node := range doc.Nodes {
		if node == nil {
			continue
		}
		for _, span := range node.Content {
			if span == nil || span.Type != "table_grid" {
				continue
			}
			for _, item := range deepSpans([]*paperdoc.Span{span}) {
				for _, color := range spanInks(doc, item) {
					found[color] = true
				}
			}
		}
	}
	return found
}

// HiddenDistance is the OKLab distance from white within which an ink is the paper's colour: white,
// a near white or a faint tint. A saturated ink as light as the paper (pure yellow, 1.07:1) is no
// hiding: the PDF shows it, as a colour (slides 0013), and the page adjusts it to read.
const HiddenDistance = 0.1

// paperLike: the ink is within HiddenDistance of white.
func paperLike(ink RGB) bool {
	lightness, chroma, _ := ink.oklch()
	return math.Hypot(1-lightness, chroma) < HiddenDistance
}

// headingInks are the inks of headings' text.
func headingInks(doc *paperdoc.Document) map[string]bool {
	found := map[string]bool{}
	for _, node := range doc.Nodes {
		if node == nil || node.Type != "heading" {
			continue
		}
		for _, span := range deepSpans(node.Content) {
			for _, color := range spanInks(doc, span) {
				found[color] = true
			}
		}
	}
	return found
}
