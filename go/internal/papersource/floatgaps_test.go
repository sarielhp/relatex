// suite: unit
package papersource

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// gapDocument is a document of one section with the named blocks: h is a heading, r an entry of the references, l a list, f a float with a
// caption of the same name, c words that end in a colon, m a display and w other words.
func gapDocument(blocks ...string) *paperdoc.Document {
	document := &paperdoc.Document{Root: "root", Nodes: map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"section"}}, "section": {ID: "section", Type: "section", Children: blocks}}}
	kinds := map[byte]string{'h': "heading", 'r': "paragraph", 'l': "ordered_list", 'f': "figure_float", 'c': "paragraph", 'm': "display_math", 'w': "paragraph"}
	for _, id := range blocks {
		text := "words"
		if id[0] == 'c' {
			text = "The methods are:"
		}
		span := &paperdoc.Span{Type: "text", Text: &text}
		if id[0] == 'r' {
			span.BibliographyEntry = new(int64(id[1] - '0'))
		}
		node := &paperdoc.Node{ID: id, Type: kinds[id[0]], Content: []*paperdoc.Span{span}}
		if id[0] == 'f' {
			node.Content, node.Children = nil, []string{"caption" + id}
			document.Nodes["caption"+id] = &paperdoc.Node{ID: "caption" + id, Type: "paragraph", Content: []*paperdoc.Span{span}}
		}
		document.Nodes[id] = node
	}
	return document
}

func TestFloatsLeaveWhatBelongsTogether(t *testing.T) {
	top, below := map[string]linePlace{"c": {1, 600}, "captionf": {1, 90}}, map[string]linePlace{"c": {1, 600}, "captionf": {1, 690}}
	both := map[string]linePlace{"c": {1, 600}, "captionf": {1, 90}, "captionf2": {1, 190}}
	for name, test := range map[string]struct {
		blocks, section, root []string
		tops                  map[string]linePlace
	}{
		"behind the first entry":         {blocks: []string{"w", "r1", "f", "r2", "r3"}, section: []string{"w", "f", "r1", "r2", "r3"}},
		"before the last entry":          {blocks: []string{"w", "r1", "r2", "f", "r3", "w2"}, section: []string{"w", "r1", "r2", "r3", "f", "w2"}},
		"under a heading":                {blocks: []string{"w", "h", "r1", "f", "r2"}, section: []string{"w", "f", "h", "r1", "r2"}},
		"a section of its own":           {blocks: []string{"h", "r1", "f", "r2"}, section: []string{"h", "r1", "r2"}, root: []string{"f", "section"}},
		"two of them":                    {blocks: []string{"w", "r1", "f", "f2", "r2"}, section: []string{"w", "f", "f2", "r1", "r2"}},
		"behind the references":          {blocks: []string{"r1", "r2", "f", "w"}, section: []string{"r1", "r2", "f", "w"}},
		"before a list":                  {blocks: []string{"w", "c", "f", "l"}, section: []string{"w", "f", "c", "l"}, tops: top},
		"under a heading, before a list": {blocks: []string{"h", "c", "f", "l"}, section: []string{"h", "c", "l"}, root: []string{"f", "section"}, tops: top},
		"behind a display":               {blocks: []string{"m", "c", "f", "l"}, section: []string{"m", "c", "l", "f"}, tops: top},
		"two behind a display":           {blocks: []string{"m", "c", "f", "f2", "l", "f3"}, section: []string{"m", "c", "l", "f", "f2", "f3"}, tops: both},
		"two behind the references":      {blocks: []string{"w", "r1", "r2", "f", "f2", "r3", "f3"}, section: []string{"w", "r1", "r2", "r3", "f", "f2", "f3"}},
		"printed here":                   {blocks: []string{"w", "c", "f", "l"}, section: []string{"w", "c", "f", "l"}, tops: below},
		"no words for the list":          {blocks: []string{"w", "f", "l"}, section: []string{"w", "f", "l"}, tops: top},
	} {
		document := gapDocument(test.blocks...)
		closeGaps(document, test.tops, nil)
		if got := document.Nodes["section"].Children; !slices.Equal(got, test.section) {
			t.Errorf("%s: %v, want %v", name, got, test.section)
		}
		if test.root != nil && !slices.Equal(document.Nodes["root"].Children, test.root) {
			t.Errorf("%s: %v, want %v", name, document.Nodes["root"].Children, test.root)
		}
	}
}

// A float between a heading and its text is printed before the heading, after the first line of the text, or there.
func TestFloatsLeaveAHeadingAndItsText(t *testing.T) {
	left, right, wide := reading.Extent{Left: 50, Right: 290}, reading.Extent{Left: 305, Right: 545}, reading.Extent{Left: 50, Right: 545}
	for name, test := range map[string]struct {
		blocks, section, root []string
		place                 linePlace
		column                reading.Extent
	}{
		"at the top of the next column":    {[]string{"h", "f", "w"}, []string{"h", "w", "f"}, []string{"section"}, linePlace{2, 90}, right},
		"at the top of the page":           {[]string{"h", "f", "w"}, []string{"h", "w"}, []string{"f", "section"}, linePlace{2, 90}, left},
		"over both columns":                {[]string{"w2", "h", "f", "w"}, []string{"w2", "f", "h", "w"}, []string{"section"}, linePlace{2, 90}, wide},
		"on the next page":                 {[]string{"h", "f", "f2", "w"}, []string{"h", "w", "f", "f2"}, []string{"section"}, linePlace{3, 90}, left},
		"printed there":                    {[]string{"h", "f", "w"}, []string{"h", "f", "w"}, []string{"section"}, linePlace{2, 630}, left},
		"at a place that is not known":     {[]string{"h", "f", "w"}, []string{"h", "f", "w"}, []string{"section"}, linePlace{}, left},
		"nothing but the heading's floats": {[]string{"h", "f"}, []string{"h", "f"}, []string{"section"}, linePlace{3, 90}, left},
	} {
		document := gapDocument(test.blocks...)
		tops := map[string]linePlace{"h": {2, 600}, "w": {2, 650}, "captionf": test.place, "captionf2": test.place}
		if test.place.page == 0 {
			delete(tops, "captionf")
		}
		closeGaps(document, tops, map[string][]reading.Extent{"h": {left}, "w": {left}, "captionf": {test.column}, "captionf2": {test.column}})
		if section, root := document.Nodes["section"].Children, document.Nodes["root"].Children; !slices.Equal(section, test.section) || !slices.Equal(root, test.root) {
			t.Errorf("%s: %v in %v, want %v in %v", name, section, root, test.section, test.root)
		}
	}
}

func TestAFloatUnderTwoHeadings(t *testing.T) {
	document := gapDocument("h", "f", "s")
	document.Nodes["s"] = &paperdoc.Node{ID: "s", Type: "section", Children: []string{"h2", "w"}}
	line := []reading.Extent{{Left: 50, Right: 290}}
	for id, kind := range map[string]string{"h2": "heading", "w": "paragraph"} {
		document.Nodes[id] = &paperdoc.Node{ID: id, Type: kind}
	}
	closeGaps(document, map[string]linePlace{"h": {2, 600}, "h2": {2, 620}, "w": {2, 650}, "captionf": {3, 90}},
		map[string][]reading.Extent{"h": line, "h2": line, "w": line, "captionf": line})
	if got := document.Nodes["s"].Children; !slices.Equal(got, []string{"h2", "w", "f"}) {
		t.Errorf("the subsection has %v", got)
	}
}
