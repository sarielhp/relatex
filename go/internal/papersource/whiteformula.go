package papersource

import (
	"math"
	"strconv"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/pdfpaint"
	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
)

// A logo in an invisible credit can include a formula. Text on either side
// cannot establish its colour. Require one retained glyph, its own shipout
// paint, and a unique binding to this paragraph. Uncertainty leaves it visible.
func (s *Source) bindWhiteFormulas(records []map[string]any, doc *paperdoc.Document, glyphs printtree.Glyphs, prefixes map[int64][]pdfpaint.WhiteGlyph) {
	if glyphs == nil || doc == nil || len(prefixes) == 0 {
		return
	}
	var leaves []printtree.Leaf
	for _, block := range doc.Nodes {
		span, formula := paperdoc.WhiteFormula(doc, block)
		if span == nil || span.Color != nil {
			continue
		}
		if leaves == nil {
			if !contrast.HiddenOf(doc)[contrast.Paper] {
				return
			}
			loaded, err := glyphs()
			if err != nil || len(loaded) == 0 {
				return
			}
			leaves = loaded
		}
		slot, ok := singleFormulaGlyph(leaves, formula)
		if !ok || s.flowBlocks[slot] == "" || s.flowBlocks[slot] != nodeInspectionKey(block) {
			continue
		}
		if whiteFormulaPaint(records, slot, formula) && s.onBarePaper(slot, formula, prefixes[slot.Page]) {
			span.Color = new(contrast.Paper)
		}
	}
}

func singleFormulaGlyph(leaves []printtree.Leaf, formula int64) (reading.SlotKey, bool) {
	var key reading.SlotKey
	for _, glyph := range leaves {
		if glyph.Formula != formula {
			continue
		}
		if key.Page != 0 || glyph.Page < 1 || glyph.Owner < 1 || glyph.Slot < 1 || glyph.Picture != 0 || glyph.Copy != 0 {
			return reading.SlotKey{}, false
		}
		key = reading.SlotKey{Owner: glyph.Owner, Slot: glyph.Slot, Page: int64(glyph.Page)}
	}
	if key.Page == 0 {
		return reading.SlotKey{}, false
	}
	for _, glyph := range leaves {
		if glyph.Owner == key.Owner && glyph.Slot == key.Slot && glyph.Formula != formula {
			return reading.SlotKey{}, false
		}
	}
	return key, true
}

// Match the PDF's initial white glyphs to shipout, one by one up to and
// including this formula. A missing backdrop record alone does not prove white.
func (s *Source) onBarePaper(key reading.SlotKey, formula int64, prefix []pdfpaint.WhiteGlyph) bool {
	if len(prefix) == 0 {
		return false
	}
	match := false
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		if int64(page.Page) != key.Page {
			return true, nil
		}
		match = matchesWhitePrefix(page, prefix, formula)
		return false, nil
	})
	return err == nil && match
}

func matchesWhitePrefix(page glyphMapPage, prefix []pdfpaint.WhiteGlyph, formula int64) bool {
	g := page.Glyphs
	var x, y int64
	for at := range min(len(prefix), len(g.Text), len(g.DX), len(g.DY), len(g.Formula), len(g.Flags)) {
		x, y = x+g.DX[at], y+g.DY[at]
		if prefix[at].Text != g.Text[at] || g.Text[at] == "" {
			return false
		}
		if g.Formula[at] == formula {
			_, transformed := page.Matrices[strconv.Itoa(at+1)]
			return !transformed && g.Flags[at]&unknownPosition == 0 &&
				math.Abs(prefix[at].X-bigPoints(x)) <= 0.05 && math.Abs(prefix[at].Y-bigPoints(y)) <= 0.05
		}
	}
	return false
}

// The collector omits black paint. Even a single white fact is ambiguous if
// the same slot shipped twice, or if other retained nodes share the formula.
func whiteFormulaPaint(records []map[string]any, key reading.SlotKey, formula int64) bool {
	var evidence whitePaintEvidence
	for _, record := range records {
		switch record["kind"] {
		case "flow_occurrence":
			first, _ := record["first"].(int64)
			if !coversWhiteSlot(record, key, first) {
				continue
			}
			if first < 1 || record["page"] != key.Page {
				return false
			}
			evidence.shipped++
		case "slot_fact":
			if record["type"] != "text_paint" || record["owner"] != key.Owner || record["slot"] != key.Slot {
				continue
			}
			if record["page"] != key.Page || record["color"] != contrast.Paper {
				return false
			}
			evidence.paints++
		default:
			if record["formula"] == formula && !evidence.addMath(record, key.Page) {
				return false
			}
		}
	}
	return evidence.unique()
}

func coversWhiteSlot(record map[string]any, key reading.SlotKey, first int64) bool {
	last, _ := record["last"].(int64)
	return record["owner"] == key.Owner && first <= key.Slot && key.Slot <= last
}

type whitePaintEvidence struct {
	candidates, fragments, shipped, paints int
	fragment, occurrence                   int64
}

func (e *whitePaintEvidence) unique() bool {
	return e.candidates == 1 && e.fragments == 1 && e.shipped == 1 && e.paints == 1 && e.fragment > 0 && e.occurrence == e.fragment
}

func (e *whitePaintEvidence) addMath(record map[string]any, page int64) bool {
	switch record["kind"] {
	case "math_candidate":
		e.candidates++
		return record["display"] == false
	case "math_fragment":
		e.fragment, _ = record["fragment"].(int64)
		e.fragments++
		return record["nodes"] == int64(1) && record["trial"] == false
	case "math_occurrence":
		if e.occurrence != 0 || record["page"] != page || record["first"] != int64(1) || record["last"] != int64(1) {
			return false
		}
		e.occurrence, _ = record["fragment"].(int64)
		return e.occurrence > 0
	}
	return true
}
