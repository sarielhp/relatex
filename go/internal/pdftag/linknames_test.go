package pdftag

import (
	"encoding/json"
	"testing"
)

const linkNamesDocument = `{"root":"d","language":{"tag":"en"},"block_order":["p"],
"labels":{"al":{"target":"a","number":"1","counter":"algorithm"},"st":{"target":"p2","number":"2","counter":"ALG@line"},
 "fig":{"target":"a","number":"2","counter":"figure"},"x":{"target":"a","number":"23"},"le":{"target":"l","number":"4","counter":"lemma"}},
"nodes":{
 "d":{"id":"d","type":"document","children":["p","a"]},
 "p":{"id":"p","type":"paragraph","content":[
  {"type":"reference","text":"1","label":"al","target":"a"},{"type":"text","text":", "},
  {"type":"reference","text":"2","label":"st","target":"p2"},{"type":"text","text":", "},
  {"type":"reference","text":"2","label":"fig","target":"a"},{"type":"text","text":", "},
  {"type":"reference","text":"23","label":"x","target":"a"},{"type":"text","text":", "},
  {"type":"reference","text":"Lemma 4","label":"le","target":"l"},{"type":"text","text":", "},
  {"type":"note_reference","text":"b","target":"n"},{"type":"text","text":", [7], "},
  {"type":"reference","text":"1","label":"al","target":"a","page":"true"}]},
 "a":{"id":"a","type":"figure_float","children":["p2","c"],"semantics":{"kind":"float"}},
 "p2":{"id":"p2","type":"paragraph"},
 "l":{"id":"l","type":"theorem","semantics":{"kind":"lemma","counter":"lemma"}},
 "n":{"id":"n","type":"note","semantics":{"note_kind":"endnote"}},
 "c":{"id":"c","type":"float_caption","semantics":{"kind":"caption","printed_head":"Algorithm 1"}}}}`

// A link is named by the reference its glyphs print: a line of an algorithm is not named by the algorithm, a reference of
// unknown kind or one that prints a page has its number alone, and so has a link with references to different things. A call of a note names the note.
func TestLinkNames(t *testing.T) {
	var doc document
	if err := json.Unmarshal([]byte(linkNamesDocument), &doc); err != nil {
		t.Fatal(err)
	}
	b := newBuilder(&doc)
	b.build("p")
	tagger := &tagger{builder: b, painted: map[int][]paintedGlyph{}, binding: &binding{leafOf: map[glyphRef]string{}}, linkCount: map[string]int{},
		linkHosts: map[string]*selem{}}
	for index, letter := range "1,2,2,23,Lemma4,b,[7],1" {
		tagger.painted[1] = append(tagger.painted[1], paintedGlyph{text: string(letter), baseline: [2]float64{float64(10 * index), 100}, advance: 5})
		tagger.binding.leafOf[glyphRef{1, index}] = "p"
	}
	links := map[*selem]string{}
	for _, c := range []struct {
		run  []int
		want string
	}{{[]int{0}, "Algorithm 1"}, {[]int{2}, "Line 2"}, {[]int{4}, "2"}, {[]int{6, 7}, "23"}, {[]int{9, 10, 11, 12, 13, 14}, "Lemma 4"},
		{[]int{16}, "Endnote b"}, {[]int{18, 19, 20}, ""}, {[]int{22}, "1"}} { // no reference: described by its destination
		links[tagger.newLink(b.leaves["p"], 1, c.run)] = c.want
	}
	tagger.nameLinks()
	for link, want := range links {
		if link.name != want {
			t.Errorf("name %q, want %q", link.name, want)
		}
	}
}

func TestReferenceName(t *testing.T) {
	for _, c := range []struct {
		text, kind string
		foreign    bool
		want       string
	}{{"23", "Line", false, "Line 23"}, {"Lemma 3", "Lemma", false, "Lemma 3"}, {"23", "", false, "23"}, {"23", "Line", true, "23"}} {
		if got := referenceName(c.text, c.kind, c.foreign); got != c.want {
			t.Errorf("%q %q: %q", c.text, c.kind, got)
		}
	}
}
