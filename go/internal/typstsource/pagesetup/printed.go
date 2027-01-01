package pagesetup

// PrintedPages is the print PDF's pages each node's glyphs are on, in page order (the glyph owners,
// decision 105), where the node's first printed line stands, its glyphs and its drawn pictures.
type PrintedPages struct {
	byNode    map[string][]int
	tops      map[string]float64
	baselines map[string]float64
	glyphs    map[string][]Glyph
	pictures  map[string]Picture
}

// Glyph is one printed glyph's page and baseline origin (bp from the page's top-left corner).
type Glyph struct {
	Page int
	X, Y float64
	Text string
}

// Picture is a drawn picture's page and box (left, top, right, bottom in bp from the page's
// top-left corner, as the glyphs are).
type Picture struct {
	Page int
	Box  [4]float64
}

// NewPrintedPages is the pages of each node, nil when there is no record.
func NewPrintedPages(byNode map[string][]int) *PrintedPages {
	if byNode == nil {
		return nil
	}
	return &PrintedPages{byNode: byNode}
}

// WithTops records, per node, the highest glyph baseline on the node's first print page (bp from
// the page top, as the glyph owners give it).
func (p *PrintedPages) WithTops(tops map[string]float64) *PrintedPages {
	if p != nil {
		p.tops = tops
	}
	return p
}

// WithBaselines records, per node, the baseline holding most of its glyphs on its first print page.
func (p *PrintedPages) WithBaselines(baselines map[string]float64) *PrintedPages {
	if p != nil {
		p.baselines = baselines
	}
	return p
}

// WithGlyphs records, per owning node, the page and baseline origin of each of its glyphs.
func (p *PrintedPages) WithGlyphs(glyphs map[string][]Glyph) *PrintedPages {
	if p != nil {
		p.glyphs = glyphs
	}
	return p
}

// WithPictures records the drawn pictures by their image node, with their page and box.
func (p *PrintedPages) WithPictures(pictures map[string]Picture) *PrintedPages {
	if p != nil {
		p.pictures = pictures
	}
	return p
}

// Glyphs is the page and baseline origin of each glyph the node owns.
func (p *PrintedPages) Glyphs(id string) []Glyph {
	if p == nil {
		return nil
	}
	return p.glyphs[id]
}

// LastAbove is the lowest baseline above the given one among the glyphs on the page between left and right whose nodes
// are not skipped; 0 when none is.
func (p *PrintedPages) LastAbove(page int, left, right, baseline float64, skip func(id string) bool) float64 {
	last := 0.0
	if p == nil {
		return last
	}
	for id, glyphs := range p.glyphs {
		for _, glyph := range glyphs {
			if glyph.Page == page && glyph.X >= left && glyph.X <= right && glyph.Y < baseline && glyph.Y > last && !skip(id) {
				last = glyph.Y
			}
		}
	}
	return last
}

// Picture is the drawn picture of the image node, with its page and box; false when it has none.
func (p *PrintedPages) Picture(id string) (Picture, bool) {
	if p == nil {
		return Picture{}, false
	}
	picture, ok := p.pictures[id]
	return picture, ok
}

// Baseline is the node's first print page and the baseline holding most of its glyphs there
// (WithBaselines); false for a node not printed or no record.
func (p *PrintedPages) Baseline(id string) (page int, baseline float64, ok bool) {
	if p == nil {
		return 0, 0, false
	}
	return p.onFirstPage(id, p.baselines)
}

// Of is the pages the node's glyphs are on, in page order; none for a node not printed or no record.
func (p *PrintedPages) Of(id string) []int {
	if p == nil {
		return nil
	}
	return p.byNode[id]
}

// Top is the node's first print page and its highest glyph baseline there (WithTops); false for a
// node not printed or no record.
func (p *PrintedPages) Top(id string) (page int, baseline float64, ok bool) {
	if p == nil {
		return 0, 0, false
	}
	return p.onFirstPage(id, p.tops)
}

// onFirstPage: the node's first print page and its value in values; false without either.
func (p *PrintedPages) onFirstPage(id string, values map[string]float64) (int, float64, bool) {
	pages := p.byNode[id]
	value, ok := values[id]
	if len(pages) == 0 || !ok {
		return 0, 0, false
	}
	return pages[0], value, true
}
