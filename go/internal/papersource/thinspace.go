package papersource

import (
	"fmt"
	"math"
	"strconv"

	"github.com/sarielhp/relatex/internal/reading"
)

// The flow reports positive user kerns only. A later negative kern can cancel
// one, so require the recorded distance between the two shipped text glyphs,
// or a line broken between two texts at the space, which parts them on the page.
func (s *Source) bindThinSpaces(candidates map[reading.KernSlot]reading.ThinSpaceCandidate) error {
	if _, ok := s.manifest[s.streamPath+".glyphs.jsonl"]; !ok || len(candidates) == 0 {
		return nil
	}
	proved := map[reading.KernSlot]bool{}
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		g := page.Glyphs
		for at, owner := range g.Owner {
			if at >= len(g.Slot) {
				break
			}
			key := reading.KernSlot{Owner: owner, Slot: g.Slot[at]}
			if candidate, known := candidates[key]; known && !page.sameItem(at) {
				gap, measured := page.gapAfter(at, candidate.Formula)
				match := measured && (gap == candidate.Width || candidate.Formula && gap > candidate.Width && gap < 3*candidate.Width) ||
					!candidate.Formula && page.brokenAfter(at)
				prior, seen := proved[key]
				proved[key] = match && (!seen || prior) // each shipped copy must agree
			}
		}
		return true, nil
	})
	if err != nil {
		return err
	}
	for key, matches := range proved {
		if matches {
			candidates[key].Keep()
		}
	}
	return nil
}

// sameItem is whether the next glyph is of the same item: a formula is one, of many glyphs.
func (p *glyphMapPage) sameItem(at int) bool {
	g, next := &p.Glyphs, at+1
	return next < min(len(g.Owner), len(g.Slot)) && g.Owner[next] == g.Owner[at] && g.Slot[next] == g.Slot[at]
}

// brokenAfter reports whether the glyph at ends its line and the next flow item's glyph, of the same owner, stands on
// another one.
func (p *glyphMapPage) brokenAfter(at int) bool {
	g, next := &p.Glyphs, at+1
	return next < min(len(g.DY), len(g.Owner), len(g.Slot), len(g.Flags)) && g.Flags[at]&lineEnd != 0 && g.DY[next] != 0 &&
		g.Owner[next] == g.Owner[at] && g.Slot[next] == g.Slot[at]+1
}

// gapAfter is the distance, in sp, from the glyph at to the next flow item's
// glyph, when both are unwarped neighbours of the same owner on one baseline; a formula may begin or end with a script.
func (p *glyphMapPage) gapAfter(at int, formula bool) (int64, bool) {
	const scriptStep = 10 << 16
	g, next := &p.Glyphs, at+1
	if next >= min(len(g.DX), len(g.DY), len(g.Owner), len(g.Slot), len(g.Flags), len(g.Font), len(g.Char), len(g.EX)) ||
		g.Owner[next] != g.Owner[at] || g.Slot[next] != g.Slot[at]+1 || !formula && g.DY[next] != 0 || max(g.DY[next], -g.DY[next]) > scriptStep ||
		g.Flags[at]&(unknownPosition|lineEnd) != 0 || g.Flags[next]&unknownPosition != 0 {
		return 0, false
	}
	if p.Matrices[strconv.Itoa(at+1)] != nil || p.Matrices[strconv.Itoa(next+1)] != nil {
		return 0, false
	}
	metric := p.Metrics[fmt.Sprintf("%d:%d", g.Font[at], g.Char[at])]
	if len(metric) == 0 {
		return 0, false
	}
	width := math.Round(float64(metric[0]) * (1 + float64(g.EX[at])/1e6))
	return g.DX[next] - int64(width), true
}
