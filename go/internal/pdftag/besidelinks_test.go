package pdftag

import "testing"

// An icon stands behind an author's name, or before it: its Link goes into the name's paragraph, there. Between two
// authors it is the one's before it, unless the other is much nearer. Further away than the box is high or a column gutter is wide, beside a picture, on another line or over other text it is
// nobody's.
func TestALinkOverNothingStandsInTheTextBesideIt(t *testing.T) {
	glyphs := append(linkLine("Ada", 30, 100), linkLine("Bob", 47, 100)...) // from 30 to 33 and from 47 to 50
	glyphs = append(glyphs, linkLine("head", 30, 20)...)
	tagger := linkTagger(glyphs, []string{"a", "a", "a", "b", "b", "b"}, map[string]string{"a": "P", "b": "P"})
	writer := &treeWriter{t: tagger}
	ada, bob := tagger.builder.leaves["a"], tagger.builder.leaves["b"]
	for name, test := range map[string]struct {
		box  bounds
		host *selem
		at   int
	}{
		"behind":        {bounds{34, 92, 42, 103}, ada, 2},
		"between":       {bounds{35, 92, 46, 103}, ada, 2},
		"before":        {bounds{18, 92, 29, 103}, ada, -1},
		"behind Bob":    {bounds{50, 92, 58, 103}, bob, 5},
		"nearer Bob":    {bounds{41, 92, 46, 103}, bob, 2},
		"far":           {bounds{70, 92, 80, 103}, nil, 0},
		"next column":   {bounds{60, 92, 72, 104}, nil, 0},
		"picture":       {bounds{52, 60, 140, 116}, nil, 0},
		"another line":  {bounds{34, 72, 42, 83}, nil, 0},
		"over the head": {bounds{29, 12, 35, 23}, nil, 0},
	} {
		host, at := writer.besideText(1, test.box)
		if host != test.host || host != nil && at != (glyphRef{1, test.at}) {
			t.Errorf("%s: %+v at %v", name, host, at)
		}
	}
	// The page's content has a glyph that the layout skipped, so the places differ by one.
	tagger.prepared = []*prepared{{number: 1, mapper: &glyphMapper{mapping: []int{-1, 0, 1, 2, 3, 4, 5}}}}
	if _, at := writer.besideText(1, bounds{34, 92, 42, 103}); at != (glyphRef{1, 3}) {
		t.Errorf("content ordinal %v", at)
	}
}
