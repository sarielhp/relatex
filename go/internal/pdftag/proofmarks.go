package pdftag

import (
	"maps"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The signs that end proofs (decision 176). The web page names each one "End of proof"; a reader of the tagged PDF heard "black
// square" or, for the box that amsthm draws of four rules, nothing. Each is a Figure of that name in its paragraph, as an image
// that ends a proof is. A letter of a font is the last glyph of its paragraph, and a drawn box is what is painted right after
// the last glyph before it: that of its paragraph, or of the display before a paragraph that is only the sign, on the page before
// when the box begins one. A sign that is not found is left as it was, and `pdfua.proof_end` reports it.

// The least and the greatest side of a drawn box, in bp: decision 176 takes a box of at most three ems for a sign.
const (
	proofBoxLeast    = 2
	proofBoxGreatest = 36
)

// proofSign is the sign that ends the text of a leaf, host. text: the letter that it is, "" for a drawn box; after: the leaves of
// the block that stands before a box in the document, for a display's number may be painted as part of its formula.
type proofSign struct {
	host, text string
	after      []string
	apart      bool // its glyphs are bound to its own leaf, no more to the host's
}

// signLeaf is the leaf of the sign that ends a leaf's text.
func signLeaf(host string) string { return host + "#q" }

// endsProof reports whether an item is a sign that gets an element here: an image is a Figure already, and a letter must end the
// text, where its glyph is looked for.
func (b *builder) endsProof(host string, items []contentItem, index int) bool {
	item := items[index]
	return item.Type == "symbol" && item.Image == nil && (item.Text == "" || index == len(items)-1) && b.signs[signLeaf(host)] == nil
}

// endOfProof is the element of a sign among a leaf's items.
func (b *builder) endOfProof(host string, item contentItem) *selem {
	element := b.leaf("Figure", signLeaf(host))
	element.alt = paperdoc.EndOfProof
	b.signs[element.leaf] = &proofSign{host: host, text: string(normalized(item.Text))}
	return element
}

// textLeafOf is the leaf that the letter of a sign is read with: its own when its glyphs are bound to it.
func (b *builder) textLeafOf(host string) string {
	if sign := b.signs[signLeaf(host)]; sign != nil && sign.apart {
		return signLeaf(host)
	}
	return host
}

// placeSigns takes the drawn signs out of a block's pieces, those from begin on, for no glyph is theirs, and keeps what stands
// before each; white space is nothing.
func (b *builder) placeSigns(pieces []piece, begin int) []piece {
	for index := begin; index < len(pieces); {
		if pieces[index].kind != pieceSign {
			index++
			continue
		}
		if sign := b.signs[pieces[index].leaf]; sign != nil {
			sign.after = leavesBefore(pieces[:index])
		}
		pieces = slices.Delete(pieces, index, index+1)
	}
	return pieces
}

// leavesBefore are the leaves of the last block with something in it that is not white space.
func leavesBefore(pieces []piece) []string {
	var leaves []string
	for _, p := range slices.Backward(pieces) {
		if p.kind != pieceText || strings.TrimSpace(p.text) != "" {
			leaves = append(leaves, p.leaf)
		}
		if p.first && len(leaves) > 0 {
			break
		}
	}
	return leaves
}

// bindProofSigns gives the signs that are letters of a font their glyphs, the last ones of the text they end.
func (t *tagger) bindProofSigns() {
	var byLeaf map[string][]glyphRef
	for _, leaf := range slices.Sorted(maps.Keys(t.builder.signs)) {
		sign := t.builder.signs[leaf]
		if sign.text == "" {
			continue
		}
		if byLeaf == nil {
			byLeaf = t.textGlyphs()
		}
		refs := byLeaf[sign.host]
		first, last := t.lastSpelled(refs, sign.text, "")
		if first == last {
			first, last = t.afterText(refs, strings.TrimSuffix(t.leafText[sign.host].text, sign.text))
		}
		for _, ref := range refs[first:last] {
			t.binding.leafOf[ref] = leaf
			sign.apart = true
		}
	}
	if byLeaf != nil {
		t.leafText = leafExpectations(append(t.builder.pieces(), t.builder.notices...)) // notices are in no node
	}
}

// afterTextRunes is how much of the end of a text must stand before the one glyph after it.
const afterTextRunes = 8

// afterText is the range of the one glyph after a text, empty when more or none follows. A PDF may name a sign otherwise than the
// document: LaTeX's old symbol font calls the box "2" (papers/0182), and a lozenge is a diamond (papers/0201).
func (t *tagger) afterText(refs []glyphRef, text string) (first, last int) {
	read := t.readRunes(refs)
	if len(read) == 0 {
		return 0, 0
	}
	var before strings.Builder
	for _, c := range read[:len(read)-1] {
		before.WriteRune(c.r)
	}
	end := []rune(text)
	end = end[max(0, len(end)-afterTextRunes):]
	if spelled := withoutHyphens(before.String()); !strings.HasSuffix(spelled, string(end)) || len(end) == 0 && spelled != "" {
		return 0, 0
	}
	at := slices.Index(refs, read[len(read)-1].ref)
	return at, at + 1
}

// proofBox is a group of paths that touch, small enough for a sign, painted one after the other without a glyph between.
type proofBox struct {
	items   []int
	painted int // the glyphs painted before it
	box     bounds
}

// proofBoxes finds the leaves of the drawn signs of a page: item index → leaf. A box belongs to the sign that follows, in the
// document, the last text, formula or picture painted before the box, when nothing more of that comes later on the page. A small box
// within one of the page's pictures is part of the picture.
func (t *tagger) proofBoxes(page *prepared, pictures []picture) map[int]string {
	if page.failure != "" {
		return nil
	}
	leafOf := func(ordinal int) string { return t.leafAmong(page, pictures, ordinal) }
	last := lastGlyphs(page, leafOf)
	found, taken := map[int]string{}, map[string]bool{}
	for _, box := range smallBoxes(page.items) {
		if pictureOf(pictures, box.box, pictureMargin) != "" {
			continue
		}
		before, leaf := leafBefore(leafOf, box.painted)
		if leaf == "" {
			leaf = t.endOfPage(page.number - 1)
		}
		mark := t.signAfter(leaf, before, last)
		if mark == "" || taken[mark] {
			continue
		}
		taken[mark] = true
		for _, index := range box.items {
			found[index] = mark
		}
	}
	return found
}

// signAfter is the leaf of the drawn sign after a block that ends with a glyph of a leaf, "" for none. last: the last glyph of each
// leaf on the page.
func (t *tagger) signAfter(leaf string, glyph int, last map[string]int) string {
	later := func(other string) bool {
		at, stands := last[other]
		return stands && at > glyph
	}
	for _, mark := range slices.Sorted(maps.Keys(t.builder.signs)) {
		after := t.builder.signs[mark].after
		if leaf != "" && slices.Contains(after, leaf) && !slices.ContainsFunc(after, later) {
			return mark
		}
	}
	return ""
}

// endOfPage is the leaf of the last text of a page, "" when it is not known.
func (t *tagger) endOfPage(number int) string {
	for _, page := range t.prepared {
		if page != nil && page.number == number && page.failure == "" {
			pictures := t.pagePictures(page.number, page.mapper.frame)
			_, leaf := leafBefore(func(ordinal int) string { return t.leafAmong(page, pictures, ordinal) }, page.glyphs)
			return leaf
		}
	}
	return ""
}

// leafBefore is the last glyph before one that belongs to the document's text, and its leaf.
func leafBefore(leafOf func(int) string, painted int) (ordinal int, leaf string) {
	for ordinal = painted - 1; ordinal >= 0; ordinal-- {
		if leaf = textLeaf(leafOf(ordinal)); leaf != "" {
			return ordinal, leaf
		}
	}
	return -1, ""
}

// lastGlyphs are the last glyphs of each leaf on a page.
func lastGlyphs(page *prepared, leafOf func(int) string) map[string]int {
	last := map[string]int{}
	for ordinal := range page.glyphs {
		last[textLeaf(leafOf(ordinal))] = ordinal
	}
	return last
}

// textLeaf is the leaf whose text a glyph's leaf is part of: a Link's host.
func textLeaf(leaf string) string {
	host, _ := lead(linkHost(leaf))
	return host
}

// smallBoxes groups the paths of a page that are small enough for a sign. One rule alone, thin as a fraction's, is no box.
func smallBoxes(items []item) []proofBox {
	var boxes []proofBox
	for index, entry := range items {
		if entry.kind != kindPaint || !entry.boxed || !small(entry.box) {
			continue
		}
		if len(boxes) > 0 {
			open := &boxes[len(boxes)-1]
			union := bounds{min(open.box[0], entry.box[0]), min(open.box[1], entry.box[1]), max(open.box[2], entry.box[2]), max(open.box[3], entry.box[3])}
			if open.painted == entry.painted && small(union) && touches(open.box, entry.box) {
				open.items, open.box = append(open.items, index), union
				continue
			}
		}
		boxes = append(boxes, proofBox{items: []int{index}, painted: entry.painted, box: entry.box})
	}
	return slices.DeleteFunc(boxes, func(b proofBox) bool {
		return b.box[2]-b.box[0] < proofBoxLeast || b.box[3]-b.box[1] < proofBoxLeast
	})
}

// touches reports whether two boxes meet, but for the rounding of TeX's positions.
func touches(a, b bounds) bool {
	return a[0] <= b[2]+pictureMargin && b[0] <= a[2]+pictureMargin && a[1] <= b[3]+pictureMargin && b[1] <= a[3]+pictureMargin
}

func small(box bounds) bool {
	return box[2]-box[0] <= proofBoxGreatest && box[3]-box[1] <= proofBoxGreatest
}
