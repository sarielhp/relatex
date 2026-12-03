package bundle

import (
	"bytes"
	"runtime"
	"sync"

	"github.com/sarielhp/relatex/internal/svgoutline"
)

// The bundle stores a layout without the glyph fields its page SVGs already hold (decision
// 085). A measured glyph's outline binding is its paint, its origin binding and a copy of one
// SVG use (use, path, text, matrix, bounds, status), and its ink quad is that use's bounds at
// the glyph's baseline: the stored binding keeps the use index, the paint and the origin, and
// the ink quad is left out. A field is left out only when the SVG gives it back exactly, so
// reading restores the layout byte for byte and every check runs on the whole record. On a
// 303-page book (Lebl's Basic Analysis) the copies were 158 MB of a 562 MB layout.

// expandLayout restores what the bundle left out; a layout stored whole is returned as read.
func expandLayout(layout any) any {
	m, ok := layout.(object)
	if !ok || m == nil {
		return layout
	}
	record := layoutFromRecord(m)
	if pages, hasPages := record.pages.typed(); hasPages {
		record.pages.set(codePages(restorePageSVGs(pages, record.sharedPaths.raw), expandGlyph))
		record.sharedPaths.clear()
	}
	return record.record()
}

type glyphCodec func(glyph glyphRecord, uses []outlineRecord) glyphRecord

// codePages applies the codec to every glyph of every page with an SVG, pages in parallel.
func codePages(pages []any, codec glyphCodec) []any {
	mapped := make([]any, len(pages))
	failures := make([]any, len(pages))
	work := make(chan int)
	var group sync.WaitGroup
	for range max(1, runtime.GOMAXPROCS(0)) {
		group.Go(func() {
			for index := range work {
				mapped[index], failures[index] = codePage(pages[index], codec)
			}
		})
	}
	for index := range pages {
		work <- index
	}
	close(work)
	group.Wait()
	for _, failure := range failures {
		if failure != nil {
			panic(failure)
		}
	}
	return mapped
}

func codePage(value any, codec glyphCodec) (mapped any, failure any) {
	defer func() {
		if recovered := recover(); recovered != nil {
			failure = recovered
		}
	}()
	m, ok := value.(object)
	if !ok {
		return value, nil
	}
	return codePageGlyphs(pageFromRecord(m), codec), nil
}

func codePageGlyphs(page pageRecord, codec glyphCodec) object {
	glyphs, hasGlyphs := page.glyphs.typed()
	text, hasSVG := page.svg.typed()
	if !hasGlyphs || !hasSVG {
		return page.base
	}
	native := svgoutline.For(decodeSVG(text)).Uses
	uses := make([]outlineRecord, len(native))
	for i, binding := range native {
		uses[i] = outlineFromRecord(binding)
	}
	page.glyphs.set(codeGlyphs(glyphs, uses, codec))
	return page.record()
}

// compactGlyph leaves out of a glyph (and of its Unicode components) the binding fields its
// SVG use holds and an ink quad equal to the use's bounds at the baseline.
func compactGlyph(glyph glyphRecord, uses []outlineRecord) glyphRecord {
	binding, baseline, ok := codecInputs(glyph)
	if !ok {
		return glyph
	}
	result := glyph
	if equalValues(glyph.inkQuad.raw, svgoutline.Quad(binding.bounds.raw, baseline)) {
		result.inkQuad.clear()
		result.changed = true
	}
	if native := bindingUse(binding, uses); binding.paint.present && binding.origin.present &&
		native != nil && equalValues(without(binding.base, "paint", "origin_binding"), native.base) {
		result.outlineBinding.set(binding.compactRecord())
		result.changed = true
	}
	result = codeComponents(result, uses, compactGlyph)
	// Numeric equality can match an integer with a float. Compare canonical bytes
	// before omitting any field that will be reconstructed.
	if !bytes.Equal(marshal(expandGlyph(result, uses).record()), marshal(glyph.base)) {
		return glyph
	}
	return result
}

// expandGlyph restores the fields compactGlyph left out.
func expandGlyph(glyph glyphRecord, uses []outlineRecord) glyphRecord {
	binding, baseline, ok := codecInputs(glyph)
	if !ok {
		return glyph
	}
	if sameKeys(binding.base, []string{"use", "paint", "origin_binding"}) {
		if native := bindingUse(binding, uses); native != nil {
			glyph.outlineBinding.set(native.withPaint(binding))
			glyph.changed = true
			binding = *native
		}
	}
	if !glyph.inkQuad.present {
		glyph.inkQuad.set(svgoutline.Quad(binding.bounds.raw, baseline))
		glyph.changed = true
	}
	return codeComponents(glyph, uses, expandGlyph)
}

func codecInputs(glyph glyphRecord) (outlineRecord, []any, bool) {
	binding, bound := glyph.outlineBinding.typed()
	baseline, placed := glyph.baseline.typed()
	if !bound || !placed {
		return outlineRecord{}, nil, false
	}
	return outlineFromRecord(binding), baseline, true
}

func codeComponents(glyph glyphRecord, uses []outlineRecord, codec glyphCodec) glyphRecord {
	if parts, ok := glyph.components.typed(); ok {
		glyph.components.set(codeGlyphs(parts, uses, codec))
		glyph.changed = true
	}
	return glyph
}

func codeGlyphs(glyphs []any, uses []outlineRecord, codec glyphCodec) []any {
	coded := make([]any, len(glyphs))
	for index, value := range glyphs {
		coded[index] = value
		if m, ok := value.(object); ok && m != nil {
			coded[index] = codec(glyphFromRecord(m), uses).record()
		}
	}
	return coded
}

// bindingUse is the SVG use a painted binding names, or nil.
func bindingUse(binding outlineRecord, uses []outlineRecord) *outlineRecord {
	if binding.status.raw == "synthetic_space" {
		return nil
	}
	index, ok := binding.use.typed()
	if !ok || index < 0 || index >= int64(len(uses)) {
		return nil
	}
	return &uses[index]
}
