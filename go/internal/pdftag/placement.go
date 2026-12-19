package pdftag

import (
	"maps"
	"math"

	"github.com/sarielhp/relatex/internal/pdffonts"
)

// A page prepared for marking: its items, its glyph mapping and what its objects belong to.

// prepared is a page interpreted and checked.
type prepared struct {
	number  int
	items   []item
	mapper  *glyphMapper
	glyphs  int
	failure string
	objects map[int]string          // item index → leaf, for images and forms
	codes   map[string]map[int]bool // the codes shown, by font (a composite font's two bytes as one number)
	advance map[string]map[int]bool // those a later glyph is placed after, by font
}

// prepare interprets one page and maps its glyphs to the layout's.
func (t *tagger) prepare(number int, p page) *prepared {
	result := &prepared{number: number, objects: map[int]string{}}
	data, err := t.file.contentData(p)
	var paints tracePaints
	if err == nil {
		var operations []operation
		if operations, err = parseContent(data); err == nil {
			in := newInterpreter(t.file, p.resources)
			result.items, err = in.run(operations)
			result.glyphs, paints = in.glyphs, in.trace
			result.codes, result.advance = in.codes, in.advanced
		}
	}
	if err == nil {
		result.mapper, err = t.mapPage(number, result.items, t.file.frameOf(p), paints)
	}
	if err != nil {
		result.failure = err.Error()
	}
	return result
}

// mapPage maps a page's glyphs to the layout's. A page the layout's list does not cover to the last
// paint is mapped again with the list padded (padPaints); a page that mapped as it was stays so,
// because padding changes where a page that ends in forms the layout lacks is taken to end.
func (t *tagger) mapPage(number int, items []item, frame pageFrame, paints tracePaints) (*glyphMapper, error) {
	mapper, err := mapPaints(items, t.painted[number], frame, paints)
	if err == nil {
		return mapper, nil
	}
	padded := padPaints(t.painted[number], paints)
	if len(padded) == len(t.painted[number]) {
		return mapper, err
	}
	if again, errAgain := mapPaints(items, padded, frame, paints); errAgain == nil {
		t.painted[number] = padded
		return again, nil
	}
	return mapper, err
}

// padPaints extends a page's painted glyphs to the paint of the content's last glyph. The layout
// numbers every paint but binds no glyph to one it skipped, and a page whose last glyph is such a
// paint (an xy arrow tip drawn twice, nothing after it: papers6 1404) has no entry for it, so the
// glyph had no position to check and the page was left unbound.
func padPaints(painted []paintedGlyph, paints tracePaints) []paintedGlyph {
	if len(paints.of) == 0 {
		return painted
	}
	for len(painted) <= paints.of[len(paints.of)-1] {
		painted = append(painted, paintedGlyph{unknown: true})
	}
	return painted
}

// usedCodes are the codes every page shows, by font, with those a later glyph is placed
// after. When every page was interpreted, every show operator of the pages and of their forms is
// rewritten (compensate), so a width change is compensated where the glyph after it is placed.
func (t *tagger) usedCodes() map[string]pdffonts.Use {
	used := map[string]pdffonts.Use{}
	compensated := true
	for _, page := range t.prepared {
		compensated = compensated && page.items != nil
	}
	for _, page := range t.prepared {
		for font, codes := range page.codes {
			use, ok := used[font]
			if !ok {
				use = pdffonts.Use{Codes: map[int]bool{}, Advanced: map[int]bool{}, Compensated: compensated}
				used[font] = use
			}
			maps.Copy(use.Codes, codes)
			maps.Copy(use.Advanced, page.advance[font])
		}
	}
	return used
}

// leafOf is the leaf of a content ordinal's glyph, "" for an artifact.
func (t *tagger) leafOf(page *prepared, ordinal int) string {
	if page.failure != "" || ordinal >= len(page.mapper.mapping) || page.mapper.mapping[ordinal] < 0 {
		return ""
	}
	return t.binding.leafOf[glyphRef{page.number, page.mapper.mapping[ordinal]}]
}

// pageSpans are the content-ordinal ranges of the leaves whose paths are theirs (formulas,
// labels, figures).
func (t *tagger) pageSpans(page *prepared, leafOf func(int) string) []span {
	var spans []span
	index := map[string]int{}
	for ordinal := range page.glyphs {
		leaf := leafOf(ordinal)
		if leaf == "" || !t.ownsPaths(leaf) {
			continue
		}
		at, seen := index[leaf]
		if !seen {
			index[leaf] = len(spans)
			spans = append(spans, span{leaf: leaf, first: ordinal, last: ordinal})
			continue
		}
		spans[at].last = ordinal
	}
	return spans
}

func imageObject(entry item) bool {
	return entry.kind == kindObject && (entry.xobject == "Image" || entry.xobject == "Form")
}

func imageSequenceMatch(images []imagePiece, drawn map[string]bool, n int, entry item) bool {
	if n == len(images) || drawn[images[n].leaf] || images[n].size[0] <= 0 {
		return false
	}
	diff, ok := sizeMatch(images[n].size, entry)
	return ok && diff <= 0.05
}

// The text cursor can stall past a group of floats. Searching backwards
// from that one page reverses equal-sized pictures across page breaks.
// Trust paint order only when every picture has a corresponding object,
// in sequence, with just the rounding of the PDF scale (0.05 bp total).
// Keep the individual page hints if they distinguish the page breaks.
func placeImageSequence(pages []*prepared, images []imagePiece, drawn map[string]bool) bool {
	if len(images) < 2 || len(pages) < 2 {
		return false
	}
	type position struct {
		page  *prepared
		index int
	}
	var positions []position
	stalled := false
	for _, page := range pages {
		if page.failure != "" || len(page.objects) != 0 {
			return false
		}
		for index, entry := range page.items {
			if !imageObject(entry) {
				continue
			}
			n := len(positions)
			if !imageSequenceMatch(images, drawn, n, entry) {
				return false
			}
			if n > 0 && positions[n-1].page != page && images[n-1].page == images[n].page {
				stalled = true
			}
			positions = append(positions, position{page, index})
		}
	}
	if !stalled || len(positions) != len(images) {
		return false
	}
	for i, pos := range positions {
		pos.page.objects[pos.index] = images[i].leaf
	}
	return true
}

// placeImages first checks the full sequence, then looks for the closest unclaimed object whose
// size agrees within 1 bp, on the page its block was bound on first, then on the nearest page. A
// drawn picture has no such placement: its box places it (pictures.go).
func placeImages(pages []*prepared, images []imagePiece, drawn map[string]bool) {
	if placeImageSequence(pages, images, drawn) {
		return
	}
	for _, image := range images {
		if image.size[0] <= 0 || drawn[image.leaf] {
			continue
		}
		for _, page := range pagesByDistance(pages, image.page) {
			if index, ok := page.claim(image.size); ok {
				page.objects[index] = image.leaf
				break
			}
		}
	}
}

// pagesByDistance orders the pages by their distance from a page.
func pagesByDistance(pages []*prepared, number int) []*prepared {
	ordered := make([]*prepared, 0, len(pages))
	if number >= 1 && number <= len(pages) {
		ordered = append(ordered, pages[number-1])
	}
	for distance := 1; len(ordered) < len(pages) && distance <= len(pages); distance++ {
		for _, candidate := range []int{number - distance, number + distance} {
			if candidate >= 1 && candidate <= len(pages) {
				ordered = append(ordered, pages[candidate-1])
			}
		}
	}
	return ordered
}

// claim finds the closest unclaimed image or form placement whose size agrees within 1 bp.
func (page *prepared) claim(size [2]float64) (int, bool) {
	if page.failure != "" {
		return 0, false
	}
	best, bestDiff := -1, math.Inf(1)
	for index, entry := range page.items {
		if _, taken := page.objects[index]; taken || entry.kind != kindObject {
			continue
		}
		if entry.xobject != "Image" && entry.xobject != "Form" {
			continue
		}
		// Translating the same rectangle can change the last bits of
		// its measured dimensions. Preserve paint order on such ties.
		const roundoffBP = 1e-9 // far below one TeX scaled point
		if diff, ok := sizeMatch(size, entry); ok && diff < bestDiff-roundoffBP {
			best, bestDiff = index, diff
		}
	}
	return best, best >= 0
}

func sizeMatch(want [2]float64, entry item) (float64, bool) {
	best, matched := math.Inf(1), false
	check := func(have [2]float64) {
		dx, dy := math.Abs(want[0]-have[0]), math.Abs(want[1]-have[1])
		if dx <= 1 && dy <= 1 && dx+dy < best {
			best, matched = dx+dy, true
		}
	}
	// A raster's unit axes keep their original lengths after a quarter
	// turn. Match its visible page rectangle, including any crop, instead.
	visible := entry.boxed && !entry.box.empty()
	if entry.xobject != "Image" || !visible {
		check(entry.size)
	}
	if visible {
		check([2]float64{entry.box[2] - entry.box[0], entry.box[3] - entry.box[1]})
	}
	return best, matched
}

// formObjects gives a form XObject that paints glyphs, and is no image, to the leaf most of its
// glyphs belong to.
func (t *tagger) formObjects(page *prepared, leafOf func(int) string) {
	for index, entry := range page.items {
		if _, placed := page.objects[index]; placed || entry.kind != kindObject || entry.count == 0 {
			continue
		}
		votes := map[string]int{}
		best := ""
		for ordinal := entry.first; ordinal < entry.first+entry.count; ordinal++ {
			leaf := leafOf(ordinal)
			votes[leaf]++
			if votes[leaf] > votes[best] {
				best = leaf
			}
		}
		page.objects[index] = best
	}
}

// tagPage rewrites a prepared page with its marked content.
func (t *tagger) tagPage(page *prepared) pageResult {
	result := pageResult{glyphs: page.glyphs, failure: page.failure}
	if page.mapper != nil {
		result.checked = page.mapper.checked
	}
	if page.items == nil {
		return result
	}
	tags := &pageTags{number: page.number, roleOf: t.roleOf, objects: page.objects, artifacts: t.builder.artifacts, moved: t.moved,
		drawn: t.drawn, owns: t.ownsPaths, leafOf: func(ordinal int) string { return t.leafOf(page, ordinal) },
		stretched: t.stretched}
	if page.failure == "" {
		tags.spelled = func(ordinal int) string { return t.spelledAt(page, ordinal) }
		tags.pictures = t.pagePictures(page.number, page.mapper.frame)
		tags.leafOf = func(ordinal int) string {
			if leaf := t.glyphPicture(page, tags.pictures, ordinal); leaf != "" {
				return leaf
			}
			return t.leafOf(page, ordinal)
		}
		tags.spans = t.pageSpans(page, tags.leafOf)
		tags.rules = t.pageRules(page)
		t.formObjects(page, tags.leafOf)
	}
	result.content, result.marks = rewrite(page.items, tags)
	return result
}
