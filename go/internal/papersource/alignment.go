package papersource

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// Paragraph alignment (decision 116): the typeset lines of each paragraph, read from the glyph map,
// against the document's text columns (reading.Alignment). The result is the node's `align`.

// lineEnd is the glyph map's flag for the last glyph of a typeset line.
const lineEnd = 4

// lineReader gathers the typeset lines of a glyph map by the paragraph they belong to.
type lineReader struct {
	index *ownerIndex
	lines map[string][]reading.Extent
	skips map[string][]int
	order []string
	// the line being read
	left, right float64
	node        string
	skip        int
	started     bool
}

// page adds one glyph map page: each typeset line (up to its line-end flag) with the paragraph
// of its first text glyph; the formulas and hyphens in the line widen it.
func (r *lineReader) page(page glyphMapPage) {
	g := page.Glyphs
	size := len(g.Text)
	if len(g.DX) != size || len(g.DY) != size || len(g.Formula) != size || len(g.Slot) != size ||
		len(g.Flags) != size || len(g.Owner) != size || len(g.Font) != size || len(g.Char) != size {
		return
	}
	x := int64(0)
	for at := range size {
		x += g.DX[at]
		if _, moved := page.Matrices[strconv.Itoa(at+1)]; !moved && g.Flags[at]&unknownPosition == 0 {
			r.glyph(page, at, x)
		}
		if g.Flags[at]&lineEnd != 0 {
			r.skip = lineSkip(g.Flags[at])
			r.flush()
		}
	}
	r.flush()
}

func (r *lineReader) glyph(page glyphMapPage, at int, x int64) {
	g := page.Glyphs
	metric := page.Metrics[fmt.Sprintf("%d:%d", g.Font[at], g.Char[at])]
	if len(metric) == 0 {
		return
	}
	left, right := bigPoints(x), bigPoints(x+metric[0])
	if !r.started || left < r.left {
		r.left = left
	}
	if !r.started || right > r.right {
		r.right = right
	}
	r.started = true
	if r.node == "" && g.Formula[at] == 0 {
		r.node = r.index.owner(page.Page, 0, g.Owner[at], g.Slot[at], g.Text[at])
	}
}

func (r *lineReader) flush() {
	if r.started && r.node != "" {
		node, _ := strings.CutSuffix(r.node, reading.TitleSuffix)
		if _, seen := r.lines[node]; !seen {
			r.order = append(r.order, node)
		}
		r.lines[node] = append(r.lines[node], reading.Extent{Left: r.left, Right: r.right})
		if r.skips == nil {
			r.skips = map[string][]int{}
		}
		r.skips[node] = append(r.skips[node], r.skip)
	}
	r.started, r.node, r.skip = false, "", reading.SkipUnknown
}

// alignParagraphs sets `align` on the document's paragraphs that are centred or right-aligned on
// the PDF page. A build without a glyph map records nothing.
func (s *Source) alignParagraphs(document *paperdoc.Document) error {
	if _, inventoried := s.manifest[s.streamPath+".glyphs.jsonl"]; !inventoried || s.slotBlocks == nil {
		return nil
	}
	reader := &lineReader{index: newOwnerIndex(document, s.retention, s.slotBlocks, s.leads), lines: map[string][]reading.Extent{}, skips: map[string][]int{}}
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		reader.page(page)
		return true, nil
	})
	if err != nil {
		return err
	}
	paragraphs := [][]reading.Extent{}
	for _, id := range reader.order {
		if node := document.Nodes[id]; node != nil && node.Type == "paragraph" {
			paragraphs = append(paragraphs, reader.lines[id])
		}
	}
	columns := reading.TextColumns(paragraphs)
	// A block holding a table (authors set in \tabular) is placed as one box: its cells align inside it.
	for _, id := range reader.order {
		node := document.Nodes[id]
		if node == nil || node.Type != "paragraph" {
			continue
		}
		lines, room := reader.lines[id], reading.ParagraphRoom
		if holdsTable(node) {
			lines, room = []reading.Extent{reading.Hull(lines)}, reading.TableRoom
		}
		if align := reading.Confirm(reading.Alignment(lines, columns, room), reader.skips[id]); align != "" {
			node.Align = &align
		}
	}
	return nil
}

// The glyph map's flags for the skips of a broken line (tex/relatex-glyph-map.lua), on its last glyph.
const (
	centreSkip = 16
	rightSkip  = 32
	plainSkip  = 64
)

// lineSkip is the reading's skip class of a line whose last glyph has the flags.
func lineSkip(flags int64) int {
	switch {
	case flags&centreSkip != 0:
		return reading.SkipCentre
	case flags&rightSkip != 0:
		return reading.SkipRight
	case flags&plainSkip != 0:
		return reading.SkipPlain
	}
	return reading.SkipUnknown
}

// holdsTable: whether the paragraph's content has a table grid.
func holdsTable(node *paperdoc.Node) bool {
	return slices.ContainsFunc(node.Content, func(span *paperdoc.Span) bool { return span.Type == "table_grid" })
}
