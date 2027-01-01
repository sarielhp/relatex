package pdftag

import (
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Calls of notes (decision 121, amendment 7). A call that is a link is its Link. One that is not, a raised digit in the
// text, is a Reference element of its paragraph that refers to its note, and the note refers back to its calls, as
// PDF/UA-2 wants of both (8.2.5.14). Its glyphs leave the paragraph's leaf as a Link's do, and are read as part of its text.

// inlineText reports whether an element's marked content is part of the text of the leaf it is in.
func inlineText(role string) bool { return role == "Link" || role == "Reference" }

// NoteCallReport counts the calls of notes by what they are in the tagged PDF.
type NoteCallReport struct {
	Links      int      `json:"links"`
	References int      `json:"references"`
	Unbound    []string `json:"unbound,omitempty"` // calls whose note or glyphs were not found
}

// noteCall is a call in a leaf's text, or a reference: its characters' places in the text, the note it calls or the node it
// leads to, a reference's label, and the text it prints.
type noteCall struct {
	from, to int
	target   string
	label    string
	text     string
	page     bool // whether the text is a page, not the label's number
}

// displayCall is the call of a note behind a displayed formula. The document has it beside the formula, whose leaf holds its
// glyph, as it holds the equation's number; nothing in the formula's MathML would say it. It is a paragraph of its own
// after the formula.
type displayCall struct {
	leaf, formula string
	text, number  string // the call's text, and the equation's number, which may be painted after it
}

// displayCallLeaf is the leaf of the call at a place in a display's content.
func displayCallLeaf(display string, index int) string { return display + "#c" + strconv.Itoa(index) }

func (b *builder) displayCall(display string, index int, item contentItem, formula, number string) *selem {
	leaf := displayCallLeaf(display, index)
	b.calls = append(b.calls, displayCall{leaf, formula, string(normalized(item.Text)), string(normalized(number))})
	return b.leaf("P", leaf)
}

// bindDisplayCalls gives such calls their glyphs: the last of the formula, but for its number. From the last call to the
// first, for a formula may have two.
func (t *tagger) bindDisplayCalls() {
	if len(t.builder.calls) == 0 {
		return
	}
	byLeaf := t.textGlyphs()
	for _, call := range slices.Backward(t.builder.calls) {
		refs := byLeaf[call.formula]
		first, last := t.lastSpelled(refs, call.text, call.number)
		if first == last {
			continue
		}
		byLeaf[call.formula] = slices.Delete(slices.Clone(refs), first, last)
		for _, ref := range byLeaf[call.leaf] {
			delete(t.binding.leafOf, ref)
		}
		for _, ref := range refs[first:last] {
			t.binding.leafOf[ref] = call.leaf
		}
	}
}

// lastSpelled is the range of the glyphs that spell a text at the end, or before a trailing number; an empty one when none
// do.
func (t *tagger) lastSpelled(refs []glyphRef, text, trailing string) (first, last int) {
	read := t.readRunes(refs)
	plain := make([]rune, len(read))
	for index, c := range read {
		plain[index] = c.r
	}
	spelled := string(plain)
	if !strings.HasSuffix(spelled, text) {
		spelled = strings.TrimSuffix(spelled, trailing)
	}
	if text == "" || !strings.HasSuffix(spelled, text) {
		return 0, 0
	}
	end := len([]rune(spelled))
	start := end - len([]rune(text))
	return slices.Index(refs, read[start].ref), slices.Index(refs, read[end-1].ref) + 1
}

// bindNoteCalls binds the glyphs of each call that no link holds to a Reference.
func (t *tagger) bindNoteCalls() {
	texts := readingTexts(t.builder.pieces())
	var byLeaf map[string][]glyphRef
	for _, leaf := range slices.Sorted(maps.Keys(texts)) {
		host, text := t.builder.leaves[leaf], texts[leaf]
		if len(text.calls) == 0 || host == nil || !textRoles[host.role] {
			continue
		}
		if byLeaf == nil {
			byLeaf = t.textGlyphs()
		}
		read := t.readRunes(byLeaf[leaf])
		places := besides(read, text.runes)
		for _, call := range text.calls {
			t.bindNoteCall(host, t.builder.notesByID[call.target], callGlyphs(read, places, call), string(text.runes[call.from:call.to]))
		}
	}
}

// callGlyphs are the glyphs of a call; none when not all of its characters are found.
func callGlyphs(read []readRune, places []int, call noteCall) []glyphRef {
	var refs []glyphRef
	found := 0
	for at, place := range places {
		if place < call.from || place >= call.to {
			continue
		}
		found++
		if ref := read[at].ref; !slices.Contains(refs, ref) {
			refs = append(refs, ref)
		}
	}
	if found < call.to-call.from {
		return nil
	}
	return refs
}

func (t *tagger) bindNoteCall(host, note *selem, refs []glyphRef, call string) {
	linked := func(ref glyphRef) bool { return linkHost(t.binding.leafOf[ref]) != t.binding.leafOf[ref] }
	own := func(ref glyphRef) bool { return t.binding.leafOf[ref] == host.leaf && ref.page == refs[0].page }
	switch {
	case len(refs) > 0 && allOf(refs, linked):
		t.report.NoteCalls.Links++
		return
	case note == nil || len(refs) == 0 || !allOf(refs, own):
		t.report.NoteCalls.Unbound = append(t.report.NoteCalls.Unbound, call)
		return
	}
	t.report.NoteCalls.References++
	element := &selem{role: "Reference", leaf: linkLeaf(host.leaf, t.linkCount[host.leaf]), first: refs[0], ref: note}
	t.linkCount[host.leaf]++
	t.builder.leaves[element.leaf] = element
	t.linkHosts[element.leaf] = host
	host.kids = append(host.kids, element)
	note.calls = append(note.calls, element)
	for _, ref := range refs {
		t.binding.leafOf[ref] = element.leaf
	}
}

func allOf(refs []glyphRef, holds func(glyphRef) bool) bool {
	return !slices.ContainsFunc(refs, func(ref glyphRef) bool { return !holds(ref) })
}
